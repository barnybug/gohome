package api

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/barnybug/gohome/config"
	"github.com/barnybug/gohome/pubsub"
	"github.com/barnybug/gohome/pubsub/dummy"
	"github.com/barnybug/gohome/services"
)

func TestIsLoopback(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:8723", "localhost:8723", "[::1]:8723", "127.0.0.2:80"} {
		assert.True(t, isLoopback(addr), addr)
	}
	for _, addr := range []string{":8723", "0.0.0.0:8723", "[::]:8723", "192.168.1.2:8723", "gohome.lan:8723", "127.0.0.1"} {
		assert.False(t, isLoopback(addr), addr)
	}
}

func TestAccessOptionsFromEnv(t *testing.T) {
	t.Setenv(ListenEnv, "")
	t.Setenv(TokenEnv, "")
	t.Setenv(OriginsEnv, " https://Home.example.org/ ,http://localhost:3000,")
	opts, err := accessOptionsFromEnv()
	if !assert.NoError(t, err) {
		t.FailNow()
	}
	assert.Equal(t, DefaultListen, opts.listen)
	assert.Equal(t, map[string]bool{"https://home.example.org": true, "http://localhost:3000": true}, opts.origins)

	t.Setenv(ListenEnv, ":8723")
	_, err = accessOptionsFromEnv()
	assert.Error(t, err, "all interfaces without a token")

	t.Setenv(TokenEnv, "secret")
	opts, err = accessOptionsFromEnv()
	assert.NoError(t, err)
	assert.Equal(t, ":8723", opts.listen)
}

var okHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	w.Write([]byte("ok"))
})

func serve(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func TestOriginGuard(t *testing.T) {
	h := newHandler(accessOptions{origins: parseOrigins("https://home.example.org")}, okHandler)

	// not a browser, or a same-origin GET: no Origin header
	rec := serve(h, httptest.NewRequest("GET", "/devices", nil))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "", rec.Header().Get("Access-Control-Allow-Origin"))

	r := httptest.NewRequest("POST", "/query/script", nil)
	r.Header.Set("Origin", "https://evil.example.com")
	rec = serve(h, r)
	assert.Equal(t, http.StatusForbidden, rec.Code)

	r = httptest.NewRequest("POST", "/query/script", nil)
	r.Header.Set("Origin", "null")
	rec = serve(h, r)
	assert.Equal(t, http.StatusForbidden, rec.Code)

	r = httptest.NewRequest("GET", "/devices", nil)
	r.Header.Set("Origin", "https://home.example.org")
	rec = serve(h, r)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "https://home.example.org", rec.Header().Get("Access-Control-Allow-Origin"))
}

func TestTokenAuth(t *testing.T) {
	h := newHandler(accessOptions{token: "s3cret", origins: parseOrigins("https://home.example.org")}, okHandler)
	for header, code := range map[string]int{
		"":               http.StatusUnauthorized,
		"Bearer wrong":   http.StatusUnauthorized,
		"Bearer s3cret2": http.StatusUnauthorized,
		"Basic s3cret":   http.StatusUnauthorized,
		"Bearer s3cret":  http.StatusOK,
		"bearer s3cret":  http.StatusOK,
	} {
		r := httptest.NewRequest("GET", "/devices", nil)
		if header != "" {
			r.Header.Set("Authorization", header)
		}
		rec := serve(h, r)
		assert.Equal(t, code, rec.Code, header)
	}

	// a browser's preflight carries no credentials
	r := httptest.NewRequest("OPTIONS", "/query/status", nil)
	r.Header.Set("Origin", "https://home.example.org")
	r.Header.Set("Access-Control-Request-Method", "POST")
	r.Header.Set("Access-Control-Request-Headers", "authorization")
	rec := serve(h, r)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "authorization", rec.Header().Get("Access-Control-Allow-Headers"))
	assert.Equal(t, "", rec.Body.String(), "preflight must not reach the api")
}

func setupDummy() *dummy.Publisher {
	services.Config = config.ExampleConfig
	pub := &dummy.Publisher{}
	services.Publisher = pub
	services.Subscriber = &dummy.Subscriber{}
	return pub
}

func TestQueryRequiresPost(t *testing.T) {
	pub := setupDummy()
	rec := serve(router(), httptest.NewRequest("GET", "/query/script?q=echo.sh", nil))
	assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)
	assert.Equal(t, "POST", rec.Header().Get("Allow"))
	assert.Empty(t, pub.Events)
}

func TestQueryPost(t *testing.T) {
	pub := setupDummy()
	form := url.Values{"q": {"echo.sh a"}, "timeout": {"1"}}
	r := httptest.NewRequest("POST", "/query/script", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := serve(router(), r)
	assert.Equal(t, http.StatusOK, rec.Code)
	if !assert.Len(t, pub.Events, 1) {
		t.FailNow()
	}
	assert.Equal(t, "query", pub.Events[0].Topic)
	assert.Equal(t, "script echo.sh a", pub.Events[0].StringField("query"))
}

func TestConfigPostPublishesRaw(t *testing.T) {
	pub := setupDummy()
	yaml := "general:\n  email:\n    admin: admin@example.com\n"
	rec := serve(router(), httptest.NewRequest("POST", "/config?path=config", strings.NewReader(yaml)))
	assert.Equal(t, http.StatusOK, rec.Code)
	if !assert.Len(t, pub.Events, 1) {
		t.FailNow()
	}
	ev := pub.Events[0]
	assert.Equal(t, "config", ev.Topic)
	assert.True(t, ev.Retained)

	// what a service receives over mqtt is the config that was posted
	received := pubsub.Parse(ev.String(), "config")
	if !assert.NotNil(t, received) {
		t.FailNow()
	}
	conf, err := config.OpenRaw(received.Bytes())
	if !assert.NoError(t, err) {
		t.FailNow()
	}
	assert.Equal(t, "admin@example.com", conf.General.Email.Admin)
}

func TestConfigPathMustBeConfig(t *testing.T) {
	pub := setupDummy()
	rec := serve(router(), httptest.NewRequest("POST", "/config?path=configx", strings.NewReader("a: b\n")))
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Empty(t, pub.Events)
}
