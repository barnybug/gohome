package mqtt

import (
	"log"
	"strings"
	"sync"
	"time"

	"github.com/barnybug/gohome/pubsub"
	MQTT "github.com/eclipse/paho.mqtt.golang"
)

type eventFilter func(*pubsub.Event) bool

// channelSize is how many events a channel holds before publishHandler blocks.
const channelSize = 16

// eventChannel passes on the events matching topics. C is nil while still
// subscribing: nothing can be reading it yet, so events are held in pending.
type eventChannel struct {
	C       chan *pubsub.Event
	pending []*pubsub.Event
	topics  []pubsub.Topic
}

func (ch *eventChannel) send(event *pubsub.Event) {
	if ch.C == nil {
		ch.pending = append(ch.pending, event)
		return
	}
	ch.C <- event
}

// open creates C, holding the pending events.
func (ch *eventChannel) open() {
	ch.C = make(chan *pubsub.Event, len(ch.pending)+channelSize)
	for _, event := range ch.pending {
		ch.C <- event
	}
	ch.pending = nil
}

// How long to wait for the broker to acknowledge a (un)subscribe. The client can
// lose the acknowledgement if the connection drops, so don't wait forever:
// connectHandler puts the subscriptions right on reconnecting.
const ackTimeout = 10 * time.Second

// Subscriber struct
//
// A broker may deliver a message once for each subscription it matches, so
// overlapping subscriptions (gohome/# and gohome/query/#) mean duplicates. Only
// the widest topics are therefore kept subscribed at the broker, and
// publishHandler passes each message on to all the channels it matches.
type Subscriber struct {
	broker       *Broker
	channels     []*eventChannel
	channelsLock sync.Mutex
	// topicCount is the number of channels wanting each mqtt topic
	topicCount map[string]int
	// subscribeLock guards topicCount, and is held while updating the broker so
	// that its subscriptions are changed in step.
	subscribeLock sync.Mutex
	persist       bool
}

func NewSubscriber(broker *Broker, persist bool) *Subscriber {
	return &Subscriber{broker: broker, topicCount: map[string]int{}, persist: persist}
}

func (self *Subscriber) ID() string {
	return self.broker.Id()
}

// publishHandler passes a message on to the channels it matches. While it is
// blocked on a full channel, the client handles nothing else, including
// acknowledgements, and its Unsubscribe deadlocks. So the broker's subscriptions
// must not be changed while waiting for something to read a channel.
func (self *Subscriber) publishHandler(client MQTT.Client, msg MQTT.Message) {
	topic := msg.Topic()[7:] // skip "gohome/"
	body := string(msg.Payload())
	event := pubsub.Parse(body, topic)
	if event == nil {
		return
	}
	event.SetRetained(msg.Retained())
	self.channelsLock.Lock()
	// fmt.Printf("Event: %+v\n", event)
	for _, ch := range self.channels {
		for _, t := range ch.topics {
			if t.Match(topic) {
				// fmt.Printf("Sending to: %+v\n", ch.topics)
				ch.send(event)
				break
			}
		}
	}
	self.channelsLock.Unlock()
}

func (self *Subscriber) connectHandler(client MQTT.Client) {
	if self.persist {
		return // unnecessary on persistent connections
	}
	// (re)subscribe when (re)connected
	self.subscribeLock.Lock()
	defer self.subscribeLock.Unlock()
	if len(self.topicCount) == 0 {
		return
	}
	widest := widestTopics(self.topicCount)
	log.Println("Connected, subscribing:", widest)
	self.brokerSubscribe(widest)
	// the broker may remember narrower topics from before
	var covered []string
	for topic := range self.topicCount {
		if !widest[topic] {
			covered = append(covered, topic)
		}
	}
	self.brokerUnsubscribe(covered)
}

// covers returns true if every message matching mqtt topic b also matches a.
func covers(a, b string) bool {
	if a == b {
		return true
	}
	if !strings.HasSuffix(a, "/#") {
		return false
	}
	// a/# matches a itself, as well as anything below it
	a = strings.TrimSuffix(a, "/#")
	b = strings.TrimSuffix(b, "/#")
	return a == b || strings.HasPrefix(b, a+"/")
}

// widestTopics returns the topics not covered by any other.
func widestTopics(topics map[string]int) map[string]bool {
	ret := map[string]bool{}
	for topic := range topics {
		covered := false
		for other := range topics {
			if other != topic && covers(other, topic) {
				covered = true
				break
			}
		}
		if !covered {
			ret[topic] = true
		}
	}
	return ret
}

func waitAck(token MQTT.Token, action string) {
	if !token.WaitTimeout(ackTimeout) {
		log.Printf("Timed out %s", action)
	} else if token.Error() != nil {
		log.Printf("Error %s: %s", action, token.Error())
	}
}

func (self *Subscriber) brokerSubscribe(topics map[string]bool) {
	if len(topics) == 0 {
		return
	}
	subs := map[string]byte{}
	for topic := range topics {
		subs[topic] = 1 // QOS
	}
	// nil = all messages go to the default handler
	waitAck(self.broker.client.SubscribeMultiple(subs, nil), "subscribing")
}

func (self *Subscriber) brokerUnsubscribe(topics []string) {
	if len(topics) == 0 {
		return
	}
	waitAck(self.broker.client.Unsubscribe(topics...), "unsubscribing")
}

// updateTopics adjusts the number of channels wanting topics by delta, and
// updates the broker's subscriptions to match. subscribeLock must be held.
func (self *Subscriber) updateTopics(topics []string, delta int) {
	before := widestTopics(self.topicCount)
	subs := map[string]bool{}
	for _, topic := range topics {
		if self.topicCount[topic] == 0 {
			// Subscribe to new topics even if already covered, as this is what
			// makes the broker send their retained messages.
			subs[topic] = true
		}
		self.topicCount[topic] += delta
		if self.topicCount[topic] <= 0 {
			delete(self.topicCount, topic)
		}
	}
	after := widestTopics(self.topicCount)
	for topic := range after {
		if !before[topic] {
			subs[topic] = true
		}
	}
	var unsubs []string
	for topic := range before {
		if !after[topic] {
			unsubs = append(unsubs, topic)
		}
	}
	for topic := range subs {
		if !after[topic] {
			unsubs = append(unsubs, topic)
		}
	}
	// subscribe first, so that no messages are missed in between
	self.brokerSubscribe(subs)
	self.brokerUnsubscribe(unsubs)
}

func topicToMqtt(topic pubsub.Topic) string {
	switch topic := topic.(type) {
	case *pubsub.AllTopic:
		return "gohome/#"
	case *pubsub.ExactTopic:
		return "gohome/" + topic.Exact
	case *pubsub.PrefixTopic:
		return "gohome/" + topic.Prefix + "/#"
	default:
		log.Panicln("Topic type unsupported")
	}
	return ""
}

func topicsToMqtt(topics []pubsub.Topic) []string {
	var ret []string
	for _, topic := range topics {
		ret = append(ret, topicToMqtt(topic))
	}
	return ret
}

func (self *Subscriber) addChannel(topics []pubsub.Topic) *eventChannel {
	self.subscribeLock.Lock()
	defer self.subscribeLock.Unlock()

	ch := &eventChannel{topics: topics}
	self.channelsLock.Lock()
	self.channels = append(self.channels, ch)
	self.channelsLock.Unlock()

	// the broker may send any number of retained messages during this
	self.updateTopics(topicsToMqtt(topics), 1)

	self.channelsLock.Lock()
	ch.open()
	self.channelsLock.Unlock()
	return ch
}

func (self *Subscriber) Subscribe(topics ...pubsub.Topic) <-chan *pubsub.Event {
	ch := self.addChannel(topics)
	return ch.C
}

func (self *Subscriber) Close(channel <-chan *pubsub.Event) {
	self.subscribeLock.Lock()
	defer self.subscribeLock.Unlock()

	var closing *eventChannel
	var channels []*eventChannel
	for _, ch := range self.channels {
		if channel == ch.C {
			closing = ch
		} else {
			channels = append(channels, ch)
		}
	}
	if closing == nil {
		return
	}

	// The reader has stopped, so discard events until the channel is removed in
	// case publishHandler is blocked on it.
	go func() {
		for range closing.C {
		}
	}()
	self.channelsLock.Lock()
	self.channels = channels
	self.channelsLock.Unlock()
	close(closing.C)

	self.updateTopics(topicsToMqtt(closing.topics), -1)
}
