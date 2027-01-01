package mqtt

import (
	"fmt"
	"sort"
	"testing"
	"time"

	MQTT "github.com/eclipse/paho.mqtt.golang"
	"github.com/stretchr/testify/assert"

	"github.com/barnybug/gohome/pubsub"
)

type doneToken struct{ MQTT.Token }

func (doneToken) Wait() bool                     { return true }
func (doneToken) WaitTimeout(time.Duration) bool { return true }
func (doneToken) Error() error                   { return nil }

type message struct {
	MQTT.Message
	topic, payload string
	retained       bool
}

func (m message) Topic() string   { return m.topic }
func (m message) Payload() []byte { return []byte(m.payload) }
func (m message) Retained() bool  { return m.retained }

// fakeBroker delivers a message once per matching subscription, like mosquitto.
type fakeBroker struct {
	MQTT.Client
	sub      *Subscriber
	subs     map[string]bool
	retained map[string]string
}

func newFakeBroker() *fakeBroker {
	fake := &fakeBroker{subs: map[string]bool{}, retained: map[string]string{}}
	broker := &Broker{client: fake}
	fake.sub = NewSubscriber(broker, false)
	return fake
}

func (f *fakeBroker) SubscribeMultiple(filters map[string]byte, _ MQTT.MessageHandler) MQTT.Token {
	for filter := range filters {
		f.subs[filter] = true
		for topic, payload := range f.retained {
			if covers(filter, topic) {
				f.sub.publishHandler(f, message{topic: topic, payload: payload, retained: true})
			}
		}
	}
	return doneToken{}
}

func (f *fakeBroker) Unsubscribe(topics ...string) MQTT.Token {
	for _, topic := range topics {
		delete(f.subs, topic)
	}
	return doneToken{}
}

func (f *fakeBroker) publish(topic, payload string) {
	for filter := range f.subs {
		if covers(filter, topic) {
			f.sub.publishHandler(f, message{topic: topic, payload: payload})
		}
	}
}

func (f *fakeBroker) subscribed() []string {
	ret := []string{}
	for topic := range f.subs {
		ret = append(ret, topic)
	}
	sort.Strings(ret)
	return ret
}

func TestCovers(t *testing.T) {
	assert.True(t, covers("gohome/#", "gohome/query/#"))
	assert.True(t, covers("gohome/#", "gohome/config"))
	assert.True(t, covers("gohome/config/#", "gohome/config"))
	assert.True(t, covers("gohome/config", "gohome/config"))
	assert.False(t, covers("gohome/config", "gohome/config/#"))
	assert.False(t, covers("gohome/config", "gohome/config/automata"))
	assert.False(t, covers("gohome/temp/#", "gohome/temperature"))
	assert.False(t, covers("gohome/query/#", "gohome/#"))
}

func TestOverlappingTopicsDeliverOnce(t *testing.T) {
	all, query := []pubsub.Topic{pubsub.All()}, []pubsub.Topic{pubsub.Prefix("query")}
	for _, order := range [][][]pubsub.Topic{{query, all}, {all, query}} {
		f := newFakeBroker()
		a := f.sub.Subscribe(order[0]...)
		b := f.sub.Subscribe(order[1]...)
		f.publish("gohome/query", "x")
		assert.Len(t, a, 1)
		assert.Len(t, b, 1)
		assert.Equal(t, []string{"gohome/#"}, f.subscribed())
	}
}

func TestCoveredTopicGetsRetained(t *testing.T) {
	f := newFakeBroker()
	f.sub.Subscribe(pubsub.All())
	f.retained["gohome/config"] = "a: b"
	ch := f.sub.Subscribe(pubsub.Exact("config"))
	assert.Len(t, ch, 1)
	assert.Equal(t, []string{"gohome/#"}, f.subscribed())
}

func TestCloseRestoresNarrowerTopics(t *testing.T) {
	f := newFakeBroker()
	query := f.sub.Subscribe(pubsub.Prefix("query"))
	all := f.sub.Subscribe(pubsub.All())
	f.sub.Close(all)
	assert.Equal(t, []string{"gohome/query/#"}, f.subscribed())
	f.publish("gohome/query", "x")
	assert.Len(t, query, 1)
	f.sub.Close(query)
	assert.Empty(t, f.subscribed())

	// and it can be subscribed again
	query = f.sub.Subscribe(pubsub.Prefix("query"))
	f.publish("gohome/query", "x")
	assert.Len(t, query, 1)
}

func TestReconnectDropsRememberedOverlap(t *testing.T) {
	f := newFakeBroker()
	f.sub.Subscribe(pubsub.Prefix("query"))
	f.sub.Subscribe(pubsub.All())
	f.subs = map[string]bool{"gohome/query/#": true}
	f.sub.connectHandler(f)
	assert.Equal(t, []string{"gohome/#"}, f.subscribed())
}

// orderedBroker delivers messages in order from another goroutine, like paho: an
// unsubscribe isn't acknowledged until the messages before it have been handled.
type orderedBroker struct {
	*fakeBroker
	queue chan func()
}

func newOrderedBroker() *orderedBroker {
	f := &orderedBroker{newFakeBroker(), make(chan func(), 1000)}
	f.sub.broker.client = f
	go func() {
		for deliver := range f.queue {
			deliver()
		}
	}()
	return f
}

func (f *orderedBroker) SubscribeMultiple(filters map[string]byte, h MQTT.MessageHandler) MQTT.Token {
	f.queue <- func() { f.fakeBroker.SubscribeMultiple(filters, h) }
	return doneToken{}
}

func (f *orderedBroker) Unsubscribe(topics ...string) MQTT.Token {
	done := make(chan bool)
	f.queue <- func() {
		f.fakeBroker.Unsubscribe(topics...)
		close(done)
	}
	<-done
	return doneToken{}
}

func within(t *testing.T, what string, fn func()) {
	t.Helper()
	done := make(chan bool)
	go func() {
		fn()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Blocked:", what)
	}
}

func TestSubscribeManyRetained(t *testing.T) {
	// more retained messages than a channel holds, arriving before Subscribe
	// returns and anything can read them
	const n = 600
	f := newOrderedBroker()
	for i := 0; i < n; i++ {
		f.retained[fmt.Sprintf("gohome/state/%d", i)] = "x"
	}
	within(t, "subscribing", func() {
		f.sub.Subscribe(pubsub.Prefix("query"))
		ch := f.sub.Subscribe(pubsub.All()) // unsubscribes query
		seen := map[string]bool{}
		for i := 0; i < n; i++ {
			seen[(<-ch).Topic] = true
		}
		assert.Len(t, seen, n)
		assert.Len(t, ch, 0)
	})
}

func TestEventsInOrderAfterSubscribing(t *testing.T) {
	f := newFakeBroker()
	f.retained["gohome/state/first"] = "x"
	ch := f.sub.Subscribe(pubsub.All())
	f.publish("gohome/state/second", "x")
	assert.Equal(t, "state/first", (<-ch).Topic)
	assert.Equal(t, "state/second", (<-ch).Topic)
}

func TestCloseWithFullChannel(t *testing.T) {
	// the reader has stopped, and delivery is blocked on its full channel
	f := newOrderedBroker()
	var ch <-chan *pubsub.Event
	within(t, "subscribing", func() { ch = f.sub.Subscribe(pubsub.All()) })
	for i := 0; i < 100; i++ {
		f.queue <- func() { f.publish("gohome/state", "x") }
	}
	for len(ch) < cap(ch) {
		time.Sleep(time.Millisecond)
	}
	within(t, "closing", func() { f.sub.Close(ch) })
	assert.Empty(t, f.subscribed())
}
