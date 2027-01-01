package mqtt

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseBroker(t *testing.T) {
	tests := []struct {
		broker, server, username, password string
	}{
		{"tcp://mqtt:1883", "tcp://mqtt:1883", "", ""},
		{"tcps://mqtt:8883", "tcps://mqtt:8883", "", ""},
		{"tcp://user:secret@mqtt:1883", "tcp://mqtt:1883", "user", "secret"},
		{"tcps://user:secret@mqtt:8883", "tcps://mqtt:8883", "user", "secret"},
		{"tcps://user@mqtt:8883", "tcps://mqtt:8883", "user", ""},
		{"tcps://user:secret@[::1]:8883", "tcps://[::1]:8883", "user", "secret"},
		{"tcps://us%40er:a%2Fb%3Fc%23d%25e%3Af@mqtt:8883", "tcps://mqtt:8883", "us@er", "a/b?c#d%e:f"},
	}
	for _, test := range tests {
		server, user, err := parseBroker(test.broker)
		if !assert.NoError(t, err, test.broker) {
			continue
		}
		assert.Equal(t, test.server, server)
		opts := createClientOpts(server, user, "test", false)
		if assert.Len(t, opts.Servers, 1) {
			assert.Equal(t, test.server, opts.Servers[0].String())
		}
		assert.Equal(t, test.username, opts.Username)
		assert.Equal(t, test.password, opts.Password)
	}
}

func TestParseBrokerInvalid(t *testing.T) {
	for _, broker := range []string{
		"127.0.0.1:1883",
		"tcps://user:secret%@mqtt:8883",
		"tcps://user:secret/x@mqtt:8883",
		"tcps://user:12/secret@mqtt:8883",
		"tcps://user:12?secret@mqtt:8883",
		"tcps://user:12#secret@mqtt:8883",
		"tcps://user:12@secret/x@mqtt:8883",
		"tcps://:secret@mqtt:8883",
	} {
		_, _, err := parseBroker(broker)
		if assert.Error(t, err, broker) {
			assert.NotContains(t, err.Error(), "secret")
		}
	}
}
