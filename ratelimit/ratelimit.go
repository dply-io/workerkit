// Package ratelimit implements the Workers Rate Limiting binding: a fixed window counter
// per key, in memory or Valkey, behind the gateway.
package ratelimit

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dply-io/workerkit/internal/resp"
)

// Store counts hits in a window.
type Store interface {
	// Incr adds one hit to key's counter for the window starting at windowStart (unix
	// seconds, aligned to period) and returns the count; the counter disappears after expiry.
	Incr(key string, windowStart int64, expiry time.Duration) (int64, error)
}

// Memory is a Store in process memory.
type Memory struct {
	mu sync.Mutex
	m  map[string]entry
}

type entry struct {
	n   int64
	exp time.Time
}

func NewMemory() *Memory { return &Memory{m: map[string]entry{}} }

func (s *Memory) Incr(key string, ws int64, expiry time.Duration) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	if len(s.m) > 10000 { // ponytail: sweep when large; fine for a dev store
		for k, e := range s.m {
			if now.After(e.exp) {
				delete(s.m, k)
			}
		}
	}
	k := key + "@" + strconv.FormatInt(ws, 10)
	e := s.m[k]
	if now.After(e.exp) {
		e = entry{exp: now.Add(expiry)}
	}
	e.n++
	s.m[k] = e
	return e.n, nil
}

// Valkey keeps one counter per key and window with INCR + EXPIRE.
type Valkey struct{ c *resp.Conn }

func NewValkey(addr, password string) *Valkey { return &Valkey{c: resp.New(addr, password)} }

func (s *Valkey) Incr(key string, ws int64, expiry time.Duration) (int64, error) {
	k := "rl:" + key + "@" + strconv.FormatInt(ws, 10)
	out, err := s.c.Do([]string{"INCR", k}, []string{"EXPIRE", k, strconv.Itoa(int(expiry.Seconds()) + 1)})
	if err != nil {
		return 0, err
	}
	return out[0].(int64), nil
}

// Handler serves POST /limit {key}. workerd injects X-Namespace, X-Limit and X-Period from
// the binding's config, so a worker cannot raise its own limit.
type Handler struct {
	Store   Store
	Resolve func(token string) (tenant string, ok bool)
	Now     func() time.Time // default time.Now
}

func (h Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	tenant, ok := h.Resolve(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	ns := r.Header.Get("X-Namespace")
	limit, e1 := strconv.ParseInt(r.Header.Get("X-Limit"), 10, 64)
	period, e2 := strconv.ParseInt(r.Header.Get("X-Period"), 10, 64)
	if !ok || ns == "" || e1 != nil || e2 != nil || period < 1 || r.Method != "POST" || r.URL.Path != "/limit" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	var req struct {
		Key string `json:"key"`
	}
	b, _ := io.ReadAll(io.LimitReader(r.Body, 4096))
	if json.Unmarshal(b, &req) != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	now := time.Now
	if h.Now != nil {
		now = h.Now
	}
	ws := now().Unix() / period * period
	n, err := h.Store.Incr(tenant+"/"+ns+"/"+req.Key, ws, time.Duration(period)*time.Second)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"success": n <= limit})
}
