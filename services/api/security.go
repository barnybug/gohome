package api

import (
	"crypto/subtle"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
)

// Environment variables controlling access to the API.
const (
	// ListenEnv is the address to listen on. Default: DefaultListen.
	ListenEnv = "GOHOME_API_LISTEN"
	// TokenEnv, if set, is a token every request must present as
	// "Authorization: Bearer <token>". It is required to listen on anything
	// other than a loopback address.
	TokenEnv = "GOHOME_API_TOKEN"
	// OriginsEnv is a comma-separated list of origins (e.g.
	// https://home.example.org) whose web pages may call the API. Requests
	// from pages on any other origin are refused.
	OriginsEnv = "GOHOME_API_ORIGINS"
)

const DefaultListen = "127.0.0.1:8723"

type accessOptions struct {
	listen  string
	token   string
	origins map[string]bool
}

func accessOptionsFromEnv() (accessOptions, error) {
	opts := accessOptions{
		listen:  os.Getenv(ListenEnv),
		token:   os.Getenv(TokenEnv),
		origins: parseOrigins(os.Getenv(OriginsEnv)),
	}
	if opts.listen == "" {
		opts.listen = DefaultListen
	}
	if opts.token == "" && !isLoopback(opts.listen) {
		return opts, fmt.Errorf("refusing to listen on %s without authentication: set %s, or %s to a loopback address", opts.listen, TokenEnv, ListenEnv)
	}
	return opts, nil
}

func parseOrigins(s string) map[string]bool {
	origins := map[string]bool{}
	for _, origin := range strings.Split(s, ",") {
		origin = strings.ToLower(strings.TrimRight(strings.TrimSpace(origin), "/"))
		if origin != "" {
			origins[origin] = true
		}
	}
	return origins
}

// isLoopback reports whether a listen address only accepts local connections.
func isLoopback(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (opts accessOptions) originAllowed(origin string) bool {
	return opts.origins[strings.ToLower(origin)]
}

// originGuard refuses requests that a browser sends on behalf of a page from an
// origin not in GOHOME_API_ORIGINS. Browsers send Origin on cross-origin
// requests and on every POST, so this stops other web sites using a browser on
// the network to reach the API. Clients other than browsers don't send it.
func originGuard(opts accessOptions, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := r.Header.Get("Origin"); origin != "" && !opts.originAllowed(origin) {
			http.Error(w, "origin not allowed", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// tokenAuth requires "Authorization: Bearer <token>", if a token is set.
func tokenAuth(token string, next http.Handler) http.Handler {
	if token == "" {
		return next
	}
	want := []byte(token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scheme, got, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		if !strings.EqualFold(scheme, "Bearer") || subtle.ConstantTimeCompare([]byte(got), want) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="gohome"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// newHandler wraps the API's routes with its access controls. CORS preflight
// requests from allowed origins are answered without a token, as browsers
// send them without credentials.
func newHandler(opts accessOptions, routes http.Handler) http.Handler {
	handler := tokenAuth(opts.token, routes)
	cors := CORSHandler{
		Handler:             handler,
		AllowOrigin:         opts.originAllowed,
		AllowHeaders:        MatchHeaders("accept", "authorization", "content-type"),
		SupportsCredentials: true,
	}
	return originGuard(opts, cors)
}
