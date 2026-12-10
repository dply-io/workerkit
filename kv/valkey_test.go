package kv

import (
	"os"
	"strconv"
	"testing"
	"time"
)

// VALKEY_ADDR=127.0.0.1:16379 go test ./kv   (docker run -p 16379:6379 valkey/valkey:8-alpine)
func TestValkey(t *testing.T) {
	addr := os.Getenv("VALKEY_ADDR")
	if addr == "" {
		t.Skip("VALKEY_ADDR not set")
	}
	s := NewValkey(addr, os.Getenv("VALKEY_PASSWORD"))
	run := strconv.FormatInt(time.Now().UnixNano(), 36) // a fresh tenant per run: no FLUSHDB, other suites share this server
	runSuite(t, Handler{Store: s, Resolve: func(tok string) (string, bool) { return "t1-" + run, tok == "tok" }})
}
