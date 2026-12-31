// Service to send and receive SMS messages via a GSM modem/USB dongle. This
// allows you to text alerts to your phone on events in the house, and also to
// command the house by text, from the numbers listed in sms.allow (or if that
// is empty, from sms.telephone).
//
// Tested with the ZTE MF110/MF627/MF636 (available some time under Three in the
// UK as a 3G dongle).
package sms

import (
	"fmt"
	"log"
	"path/filepath"
	"strings"

	"github.com/barnybug/gohome/pubsub"
	"github.com/barnybug/gohome/services"

	"github.com/barnybug/gogsmmodem"
	"github.com/tarm/serial"
)

var modem *gogsmmodem.Modem

func expandDevName() string {
	matches, _ := filepath.Glob(services.Config.SMS.Device)
	if len(matches) > 0 {
		return matches[0]
	}
	return ""
}

func normalizeNumber(number string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(" -()", r) {
			return -1
		}
		return r
	}, number)
}

// isAllowed reports whether messages from a telephone number may run queries:
// those listed in sms.allow, or if that is empty, sms.telephone.
func isAllowed(number string) bool {
	allow := services.Config.SMS.Allow
	if len(allow) == 0 {
		allow = []string{services.Config.SMS.Telephone}
	}
	number = normalizeNumber(number)
	for _, allowed := range allow {
		if allowed = normalizeNumber(allowed); allowed != "" && number == allowed {
			return true
		}
	}
	return false
}

func receiveMessage(telephone, body string) {
	fmt.Printf("Message from %s: %s\n", telephone, body)
	if !isAllowed(telephone) {
		log.Printf("Ignoring message from %s: not in sms.allow", telephone)
		return
	}
	services.SendQuery(body, "sms", telephone, "alert")
}

func sendMessage(ev *pubsub.Event) {
	telephone := services.Config.SMS.Telephone
	if t, ok := ev.Fields["telephone"].(string); ok {
		telephone = t
	}
	if msg, ok := ev.Fields["message"].(string); ok {
		log.Printf("Sending to %s: %s", telephone, msg)
		modem.SendMessage(telephone, msg)
	}
}

// Service sms
type Service struct{}

func (self *Service) ID() string {
	return "sms"
}

func (self *Service) Run() error {
	// connect to modem
	devname := expandDevName()
	if devname == "" {
		log.Fatalln("Device not found")
	}
	conf := serial.Config{Name: devname, Baud: 115200}
	var err error
	modem, err = gogsmmodem.Open(&conf, false)
	if err != nil {
		return err
	}
	log.Println("Connected")

	log.Println("Checking message storage for unread")
	msgs, err := modem.ListMessages("ALL")
	if err == nil {
		for _, msg := range *msgs {
			if msg.Status == "REC UNREAD" {
				receiveMessage(msg.Telephone, msg.Body)
			}
			// delete - any unread have been read
			modem.DeleteMessage(msg.Index)
		}
	}

	log.Println("Ready")

	events := services.Subscriber.Subscribe(pubsub.Prefix("alert"))
	for {
		select {
		case ev := <-events:
			if ev.Target() == "sms" {
				sendMessage(ev)
			}

		case p := <-modem.OOB:
			log.Printf("Received: %#v\n", p)
			switch p := p.(type) {
			case gogsmmodem.MessageNotification:
				msg, err := modem.GetMessage(p.Index)
				if err == nil {
					receiveMessage(msg.Telephone, msg.Body)
					modem.DeleteMessage(p.Index)
				}
			}

		}
	}
	return nil
}
