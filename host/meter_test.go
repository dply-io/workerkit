package host

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

type refuse struct{}

func (refuse) Error() string   { return "no pods for you" }
func (refuse) StatusCode() int { return 429 }

type rec struct {
	mu    sync.Mutex
	calls []string
	deny  error
}

func (r *rec) add(s string)        { r.mu.Lock(); r.calls = append(r.calls, s); r.mu.Unlock() }
func (r *rec) Request(t, n string) { r.add("request " + t + "/" + n) }
func (r *rec) Wake(t, n string) error {
	r.add("wake " + t + "/" + n)
	return r.deny
}
func (r *rec) Sleep(t, n string)           { r.add("sleep " + t + "/" + n) }
func (r *rec) Egress(t, n string, b int64) { r.add(fmt.Sprintf("egress %s/%s %d", t, n, b)) }

func TestMeterSeesRequestAndRefusesWake(t *testing.T) {
	h := New(nopDriver{}, t.TempDir(), "gw", ".x", time.Hour)
	m := &rec{deny: refuse{}}
	h.Meter = m
	if err := h.Deploy("org", "w", []byte(toml), "wrangler.toml", []byte("export default {}")); err != nil {
		t.Fatal(err)
	}
	rw := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("X-Worker", "w")
	h.ServeHTTP(rw, r)
	if rw.Code != 429 || rw.Body.String() != "no pods for you\n" {
		t.Fatalf("refused wake answered %d %q", rw.Code, rw.Body.String())
	}
	if h.Running("w") {
		t.Fatal("refused worker is running")
	}
	if len(h.tokens) != 0 || len(h.names) != 0 {
		t.Fatalf("refused wake left a gateway token: %d", len(h.tokens))
	}
	if got := m.calls; len(got) != 3 || got[0] != "request org/w" || got[1] != "wake org/w" || got[2] != "egress org/w 16" { // 16: the refusal's body
		t.Fatalf("calls %v", got)
	}
}

func TestMeterPairsWakeWithSleep(t *testing.T) {
	h := New(nopDriver{}, t.TempDir(), "gw", ".x", time.Hour)
	m := &rec{}
	h.Meter = m
	h.Deploy("org", "w", []byte(toml), "wrangler.toml", []byte("export default {}"))
	rw := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("X-Worker", "w")
	h.ServeHTTP(rw, r) // nopDriver's address is dead: the proxy fails and the worker is dropped
	if rw.Code != http.StatusBadGateway {
		t.Fatalf("code %d", rw.Code)
	}
	if got := m.calls; len(got) != 4 || got[1] != "wake org/w" || got[2] != "sleep org/w" || got[3][:6] != "egress" {
		t.Fatalf("calls %v", got)
	}
}
