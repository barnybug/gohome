package sms

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/barnybug/gohome/config"
	"github.com/barnybug/gohome/services"
)

func TestIsAllowedDefaultsToTelephone(t *testing.T) {
	services.Config = &config.Config{}
	assert.False(t, isAllowed("+441234567890"), "no telephone, no allow list: nobody")
	assert.False(t, isAllowed(""))

	services.Config.SMS.Telephone = "+44 1234 567890"
	assert.True(t, isAllowed("+441234567890"))
	assert.False(t, isAllowed("+449999999999"))
	assert.False(t, isAllowed(""))
}

func TestIsAllowedList(t *testing.T) {
	services.Config = &config.Config{}
	services.Config.SMS.Telephone = "+441234567890"
	services.Config.SMS.Allow = []string{"+44 7000 000001", "(+44) 7000-000002"}
	assert.True(t, isAllowed("+447000000001"))
	assert.True(t, isAllowed("+447000000002"))
	assert.False(t, isAllowed("+441234567890"), "telephone is not implied once allow is set")
}
