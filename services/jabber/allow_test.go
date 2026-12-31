package jabber

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/barnybug/gohome/config"
	"github.com/barnybug/gohome/services"
)

func TestIsAllowed(t *testing.T) {
	services.Config = &config.Config{}
	assert.False(t, IsAllowed("owner@example.org/phone"), "empty allow list allows nobody")

	services.Config.Jabber.Allow = []string{"Owner@Example.org"}
	assert.True(t, IsAllowed("owner@example.org"))
	assert.True(t, IsAllowed("owner@example.org/phone"))
	assert.True(t, IsAllowed("OWNER@example.org/laptop"))
	assert.False(t, IsAllowed("owner@example.org.evil.com/phone"))
	assert.False(t, IsAllowed("other@example.org/phone"))
	assert.False(t, IsAllowed(""))
}
