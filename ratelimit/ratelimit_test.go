package ratelimit

import (
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

func suite(t *testing.T, s Store) {
	now := time.Unix(1_800_000_020, 0) // 20 s into a 60 s window
	run := strconv.FormatInt(time.Now().UnixNano(), 36)
	h := Handler{Store: s, Resolve: func(tok string) (string, bool) { return "t-" + run + tok, tok != "" }, Now: func() time.Time { return now }}
	hit := func(tok, ns, key, limit, period string) string {
		r := httptest.NewRequest("POST", "/limit", strings.NewReader(`{"key":"`+key+`"}`))
		r.Header.Set("Authorization", "Bearer "+tok)
		r.Header.Set("X-Namespace", ns)
		r.Header.Set("X-Limit", limit)
		r.Header.Set("X-Period", period)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return strings.TrimSpace(w.Body.String())
	}
	for i := 1; i <= 3; i++ {
		if got := hit("a", "n", "ip1", "3", "60"); got != `{"success":true}` {
			t.Fatalf("hit %d: %s", i, got)
		}
	}
	if got := hit("a", "n", "ip1", "3", "60"); got != `{"success":false}` {
		t.Fatalf("over the limit: %s", got)
	}
	if got := hit("a", "n", "ip2", "3", "60"); got != `{"success":true}` {
		t.Fatalf("another key shares the counter: %s", got)
	}
	if got := hit("b", "n", "ip1", "3", "60"); got != `{"success":true}` {
		t.Fatalf("another tenant shares the counter: %s", got)
	}
	if got := hit("a", "other-ns", "ip1", "3", "60"); got != `{"success":true}` {
		t.Fatalf("another namespace shares the counter: %s", got)
	}
	now = now.Add(45 * time.Second) // next window
	if got := hit("a", "n", "ip1", "3", "60"); got != `{"success":true}` {
		t.Fatalf("the window did not reset: %s", got)
	}
	r := httptest.NewRequest("POST", "/limit", strings.NewReader(`{"key":"x"}`))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 401 {
		t.Fatalf("no token: %d", w.Code)
	}
}

func TestMemory(t *testing.T) { suite(t, NewMemory()) }

func TestValkey(t *testing.T) {
	a := os.Getenv("VALKEY_ADDR")
	if a == "" {
		t.Skip("VALKEY_ADDR not set")
	}
	suite(t, NewValkey(a, os.Getenv("VALKEY_PASSWORD")))
}
