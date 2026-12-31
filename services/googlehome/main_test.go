package googlehome

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/RangelReale/osin"
	"github.com/barnybug/gohome/config"
	"github.com/barnybug/gohome/pubsub"
	"github.com/barnybug/gohome/services"
	"github.com/stretchr/testify/assert"
)

// testStorage holds a valid token "xyz" and an expired token "old".
func testStorage() *FileStorage {
	storage := NewFileStorage()
	storage.Access["xyz"] = &osin.AccessData{
		AccessToken: "xyz",
		CreatedAt:   time.Now(),
		ExpiresIn:   3600,
	}
	storage.Access["old"] = &osin.AccessData{
		AccessToken: "old",
		CreatedAt:   time.Now().Add(-2 * time.Hour),
		ExpiresIn:   3600,
	}
	return storage
}

func TestMissingAuthorization(t *testing.T) {
	req, _ := http.NewRequest("POST", "/actions", nil)
	rr := httptest.NewRecorder()
	actionsEndpoint(rr, req, testStorage())

	assert.Equal(t, http.StatusUnauthorized, rr.Code)
}

func TestBadAuthorization(t *testing.T) {
	req, _ := http.NewRequest("POST", "/actions", nil)
	req.Header.Add("Authorization", "xyz")
	rr := httptest.NewRecorder()
	actionsEndpoint(rr, req, testStorage())

	assert.Equal(t, http.StatusUnauthorized, rr.Code)
}

func TestInvalidTokens(t *testing.T) {
	services.Config = config.ExampleConfig

	tests := map[string]string{
		"":        "Authorization token invalid",
		"unknown": "Authorization token invalid",
		"old":     "Authorization token expired",
	}
	for token, message := range tests {
		body := `{"inputs":[{"intent":"action.devices.SYNC"}],"requestId":"1"}`
		req, _ := http.NewRequest("POST", "/actions", strings.NewReader(body))
		req.Header.Add("Authorization", "Bearer "+token)
		rr := httptest.NewRecorder()
		actionsEndpoint(rr, req, testStorage())

		assert.Equal(t, http.StatusUnauthorized, rr.Code, "token %q", token)
		assert.Contains(t, rr.Body.String(), message, "token %q", token)
	}
}

func TestStorageDoesNotLogTokens(t *testing.T) {
	// storage persists to the working directory
	cwd, err := os.Getwd()
	assert.NoError(t, err)
	assert.NoError(t, os.Chdir(t.TempDir()))
	defer os.Chdir(cwd)

	var logs bytes.Buffer
	log.SetOutput(&logs)
	defer log.SetOutput(os.Stderr)

	storage := NewFileStorage()
	storage.SaveAuthorize(&osin.AuthorizeData{Code: "sensitive-code"})
	storage.LoadAuthorize("sensitive-code")
	storage.RemoveAuthorize("sensitive-code")
	storage.SaveAccess(&osin.AccessData{AccessToken: "sensitive-access", RefreshToken: "sensitive-refresh"})
	storage.LoadAccess("sensitive-access")
	storage.LoadRefresh("sensitive-refresh")
	storage.RemoveRefresh("sensitive-refresh")
	storage.RemoveAccess("sensitive-access")

	assert.Contains(t, logs.String(), "LoadAccess")
	assert.NotContains(t, logs.String(), "sensitive")
}

func TestSync(t *testing.T) {
	services.Config = config.ExampleConfig

	body := `{"inputs":[{"intent":"action.devices.SYNC"}],"requestId":"1"}`
	req, _ := http.NewRequest("POST", "/actions", strings.NewReader(body))
	req.Header.Add("Authorization", "Bearer xyz")
	rr := httptest.NewRecorder()
	actionsEndpoint(rr, req, testStorage())

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Equal(t, ApplicationJson, rr.Header().Get("Content-Type"))
	assert.Contains(t, rr.Body.String(), `{"id":"light.kitchen","type":"action.devices.types.LIGHT","traits":["action.devices.traits.OnOff"],"name":{"name":"Kitchen","nicknames":["Kitchen"]},"willReportState":false,"roomHint":"Kitchen"}`)
	assert.Contains(t, rr.Body.String(), `{"id":"light.glowworm","type":"action.devices.types.LIGHT","traits":["action.devices.traits.Brightness"],"name":{"name":"Glowworm","nicknames":["Glowworm","glow worm"]},"willReportState":false,"roomHint":"Living Room"}`)
	assert.Contains(t, rr.Body.String(), `{"id":"thermostat.living","type":"action.devices.types.THERMOSTAT","traits":["action.devices.traits.TemperatureSetting"],"name":{"name":"Living room thermostat","nicknames":["Living room thermostat"]},"willReportState":false,"attributes":{"availableThermostatModes":"heat","thermostatTemperatureUnit":"C"},"roomHint":"Living Room"}`)
}

func TestQueryLight(t *testing.T) {
	services.Config = config.ExampleConfig

	body := `{"inputs":[{"intent":"action.devices.QUERY","payload":{"devices":[{"id":"light.glowworm"}]}}],"requestId":"123"}`
	req, _ := http.NewRequest("POST", "/actions", strings.NewReader(body))
	req.Header.Add("Authorization", "Bearer xyz")
	rr := httptest.NewRecorder()
	actionsEndpoint(rr, req, testStorage())

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Equal(t, ApplicationJson, rr.Header().Get("Content-Type"))
	assert.Equal(t, `{"requestId":"123","payload":{"devices":{"light.glowworm":{"online":true}}}}
`, rr.Body.String())
}

func TestQueryThermostat(t *testing.T) {
	services.Config = config.ExampleConfig
	DeviceEvents["thermostat.living"] = map[string]*pubsub.Event{
		"thermostat": pubsub.NewEvent("thermostat", pubsub.Fields{"target": float64(17)}),
	}
	DeviceEvents["trv.living"] = map[string]*pubsub.Event{
		"temp": pubsub.NewEvent("temp", pubsub.Fields{"temp": float64(19.5)}),
	}

	body := `{"inputs":[{"intent":"action.devices.QUERY","payload":{"devices":[{"id":"thermostat.living"}]}}],"requestId":"123"}`
	req, _ := http.NewRequest("POST", "/actions", strings.NewReader(body))
	req.Header.Add("Authorization", "Bearer xyz")
	rr := httptest.NewRecorder()
	actionsEndpoint(rr, req, testStorage())

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Equal(t, ApplicationJson, rr.Header().Get("Content-Type"))
	assert.Equal(t, `{"requestId":"123","payload":{"devices":{"thermostat.living":{"online":true,"thermostatMode":"heat","thermostatTemperatureSetpoint":17,"thermostatTemperatureAmbient":19.5}}}}
`, rr.Body.String())
}
