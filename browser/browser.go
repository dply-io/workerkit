// Package browser implements the Workers Browser Rendering binding on a Chrome DevTools
// Protocol provider: acquire a session, then connectDevtools opens a WebSocket that is
// bridged byte for byte to the provider, so puppeteer and playwright style clients work.
//
// Isolation is the provider's job. A bridged connection gives the worker the whole browser
// it connects to, so the provider must start a fresh browser per WebSocket connection (as
// browserless and similar services do): configure it with BROWSER_WS_URL. A single shared
// Chrome (BROWSER_CDP_URL) shows every tenant every other tenant's pages and is accepted
// only with BROWSER_ALLOW_SHARED=1, for development.
package browser

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type session struct {
	id, tenant string
	started    time.Time
	connected  bool
}

// Handler serves the binding's /v1 routes.
type Handler struct {
	WSURL       string // provider URL that starts a browser per connection, e.g. ws://browserless:3000?token=...
	CDPURL      string // http://host:9222 of one shared Chrome (development)
	AllowShared bool
	MaxSessions int           // concurrent sessions per tenant, default 2
	AcquireTTL  time.Duration // an acquired session not connected within this is dropped, default 60 s
	Resolve     func(token string) (tenant string, ok bool)
	Client      *http.Client

	mu       sync.Mutex
	sessions map[string]*session
}

// FromEnv reads BROWSER_WS_URL, BROWSER_CDP_URL, BROWSER_ALLOW_SHARED=1 and
// BROWSER_MAX_SESSIONS. It returns nil when no provider is configured.
func FromEnv(resolve func(string) (string, bool)) *Handler {
	h := &Handler{WSURL: os.Getenv("BROWSER_WS_URL"), CDPURL: strings.TrimRight(os.Getenv("BROWSER_CDP_URL"), "/"), AllowShared: os.Getenv("BROWSER_ALLOW_SHARED") == "1", Resolve: resolve}
	h.MaxSessions, _ = strconv.Atoi(os.Getenv("BROWSER_MAX_SESSIONS"))
	if h.WSURL == "" && h.CDPURL == "" {
		return nil
	}
	if h.WSURL == "" && !h.AllowShared {
		log.Print("browser: BROWSER_CDP_URL is one shared Chrome, which every tenant would see; set BROWSER_ALLOW_SHARED=1 to use it for development, or BROWSER_WS_URL for a provider that starts a browser per connection. Browser Rendering is off.")
		return nil
	}
	return h
}

func (h *Handler) max() int {
	if h.MaxSessions > 0 {
		return h.MaxSessions
	}
	return 2
}

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func randID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// sweep drops sessions that were never connected in time. Caller holds h.mu.
func (h *Handler) sweep() {
	ttl := h.AcquireTTL
	if ttl == 0 {
		ttl = 60 * time.Second
	}
	for id, s := range h.sessions {
		if !s.connected && time.Since(s.started) > ttl {
			delete(h.sessions, id)
		}
	}
}

func (h *Handler) upstream() (*url.URL, error) {
	if h.WSURL != "" {
		return url.Parse(h.WSURL)
	}
	c := h.Client
	if c == nil {
		c = &http.Client{Timeout: 5 * time.Second}
	}
	res, err := c.Get(h.CDPURL + "/json/version")
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var v struct {
		WS string `json:"webSocketDebuggerUrl"`
	}
	if json.NewDecoder(res.Body).Decode(&v) != nil || v.WS == "" {
		return nil, errors.New("the browser did not report a debugger URL")
	}
	return url.Parse(v.WS)
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	tenant, ok := h.Resolve(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	h.mu.Lock()
	if h.sessions == nil {
		h.sessions = map[string]*session{}
	}
	h.sweep()
	mine := func() (out []*session) {
		for _, s := range h.sessions {
			if s.tenant == tenant {
				out = append(out, s)
			}
		}
		return
	}
	switch r.URL.Path {
	case "/v1/acquire":
		if len(mine()) >= h.max() {
			h.mu.Unlock()
			reply(w, 429, map[string]any{"error": fmt.Sprintf("at most %d concurrent browser sessions", h.max())})
			return
		}
		s := &session{id: randID(), tenant: tenant, started: time.Now()}
		h.sessions[s.id] = s
		h.mu.Unlock()
		reply(w, 200, map[string]string{"sessionId": s.id})
	case "/v1/sessions", "/v1/limits", "/v1/history":
		list := []map[string]any{}
		for _, s := range mine() {
			list = append(list, map[string]any{"sessionId": s.id, "startTime": s.started.UnixMilli()})
		}
		n := len(list)
		h.mu.Unlock()
		switch r.URL.Path {
		case "/v1/sessions":
			reply(w, 200, map[string]any{"sessions": list})
		case "/v1/limits":
			reply(w, 200, map[string]any{"activeSessions": list, "maxConcurrentSessions": h.max(), "allowedBrowserAcquisitions": max(h.max()-n, 0), "timeUntilNextAllowedBrowserAcquisition": 0})
		default:
			reply(w, 200, []any{})
		}
	case "/v1/close":
		id := r.URL.Query().Get("sessionId")
		if s := h.sessions[id]; s != nil && s.tenant == tenant && !s.connected {
			delete(h.sessions, id)
		}
		h.mu.Unlock()
		reply(w, 200, map[string]bool{"ok": true})
	case "/v1/connectDevtools":
		id := r.URL.Query().Get("browser_session")
		s := h.sessions[id]
		if s == nil || s.tenant != tenant || s.connected {
			h.mu.Unlock()
			reply(w, 404, map[string]string{"error": "no such browser session, or it is already connected"})
			return
		}
		s.connected = true
		h.mu.Unlock()
		defer func() { h.mu.Lock(); delete(h.sessions, id); h.mu.Unlock() }() // the connection ends the session
		up, err := h.upstream()
		if err != nil {
			log.Printf("browser: provider: %v", err)
			reply(w, 502, map[string]string{"error": "the browser provider is unavailable"})
			return
		}
		target := *up
		switch target.Scheme {
		case "ws":
			target.Scheme = "http"
		case "wss":
			target.Scheme = "https"
		}
		(&httputil.ReverseProxy{
			Director: func(req *http.Request) {
				req.URL.Scheme, req.URL.Host, req.URL.Path, req.URL.RawQuery = target.Scheme, target.Host, target.Path, target.RawQuery
				req.Host = target.Host
				for _, k := range []string{"Authorization", "X-Binding", "X-Browser-Session"} { // the tenant's token stays here
					req.Header.Del(k)
				}
			},
			ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
				log.Printf("browser: bridge: %v", err)
				http.Error(w, "browser bridge failed", http.StatusBadGateway)
			},
		}).ServeHTTP(w, r)
	default:
		h.mu.Unlock()
		reply(w, 404, map[string]string{"error": "not found"})
	}
}
