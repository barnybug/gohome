package mqtt

import (
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/barnybug/gohome/pubsub"
	MQTT "github.com/eclipse/paho.mqtt.golang"
)

type Broker struct {
	broker     string // url, without credentials
	subscriber *Subscriber
	client     MQTT.Client
}

var Client MQTT.Client

// parseBroker splits the credentials from a broker url, such as
// tcps://user:password@host:8883, leaving a url that is safe to log. Errors don't
// say what was wrong where, as that could reveal part of the password.
func parseBroker(broker string) (server string, user *url.Userinfo, err error) {
	u, err := url.Parse(broker)
	if err != nil {
		return "", nil, errors.New("invalid url (special characters in the username and password must be percent-encoded)")
	}
	user = u.User
	u.User = nil
	server = u.String()
	if strings.Contains(server, "@") {
		// the username or password was cut short, and part taken as the host
		return "", nil, errors.New("invalid url (any / ? or # in the username and password must be percent-encoded)")
	}
	if _, ok := user.Password(); ok && user.Username() == "" {
		// not allowed by mqtt: the client would leave out the password
		return "", nil, errors.New("invalid url (password without a username)")
	}
	return server, user, nil
}

func createClientOpts(server string, user *url.Userinfo, name string, persist bool) *MQTT.ClientOptions {
	// generate a client id
	hostname, _ := os.Hostname()
	clientID := fmt.Sprintf("gohome/%s-%s", hostname, name)
	opts := MQTT.NewClientOptions()
	opts.AddBroker(server)
	opts.SetClientID(clientID)
	if user != nil {
		password, _ := user.Password()
		opts.SetUsername(user.Username())
		opts.SetPassword(password)
	}
	opts.SetAutoReconnect(true)
	if persist {
		opts.SetCleanSession(true)
	} else {
		// ensure subscriptions survive across disconnections
		opts.SetCleanSession(false)
	}
	return opts
}

const RETRIES = 20

// NewBroker connects to the broker at a url: tcp://host:port, or tcps://host:port
// for TLS. It may include credentials: tcps://user:password@host:port.
func NewBroker(broker, name string) *Broker {
	server, user, err := parseBroker(broker)
	if err != nil {
		log.Fatalln("Couldn't Start mqtt:", err)
	}
	persist := false
	opts := createClientOpts(server, user, name, persist)
	ret := &Broker{broker: server}
	ret.subscriber = NewSubscriber(ret, persist)
	opts.SetDefaultPublishHandler(ret.subscriber.publishHandler)
	opts.SetOnConnectHandler(ret.subscriber.connectHandler)

	client := MQTT.NewClient(opts)
	for retry := 0; retry < RETRIES; retry++ {
		if token := client.Connect(); token.Wait() && token.Error() != nil {
			if retry == 5 {
				log.Printf("Delay connecting to mqtt: %s, continuing.", token.Error())
			}
			if retry < RETRIES-1 {
				time.Sleep(time.Second)
				continue
			}
			log.Fatalln("Couldn't Start mqtt:", token.Error())
		} else {
			break
		}
	}
	Client = client
	ret.client = client
	return ret
}

func (self *Broker) Id() string {
	return "mqtt: " + self.broker
}

func (self *Broker) Subscriber() pubsub.Subscriber {
	return self.subscriber
}

func (self *Broker) Publisher() *Publisher {
	publisher := NewPublisher(self.broker, self.client)
	return publisher
}
