package browser

import (
	"bufio"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// upstream is a stand-in provider: it completes a WebSocket handshake without checking the
// key and then echoes raw bytes (the bridge never looks inside frames).
func upstream(t *testing.T, seenAuth *string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*seenAuth = r.Header.Get("Authorization") + "|" + r.Header.Get("X-Binding") + "|" + r.URL.RawQuery
		c, rw, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer c.Close()
		rw.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: x\r\n\r\n")
		rw.Flush()
		buf := make([]byte, 64)
		for {
			n, err := rw.Read(buf)
			if err != nil {
				return
			}
			c.Write(buf[:n])
		}
	}))
}

func TestBrowser(t *testing.T) {
	var seen string
	up := upstream(t, &seen)
	defer up.Close()
	h := &Handler{WSURL: "ws" + strings.TrimPrefix(up.URL, "http") + "/devtools?token=provider-secret", MaxSessions: 2, Resolve: func(tok string) (string, bool) { return "t-" + tok, tok != "" }}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("Authorization", "Bearer "+r.Header.Get("X-Tok")) // what workerd injects
		h.ServeHTTP(w, r)
	}))
	defer srv.Close()
	get := func(tok, path string) (int, string) {
		r, _ := http.NewRequest("GET", srv.URL+path, nil)
		r.Header.Set("X-Tok", tok)
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b := make([]byte, 512)
		n, _ := res.Body.Read(b)
		return res.StatusCode, string(b[:n])
	}
	id := func(body string) string {
		i := strings.Index(body, `"sessionId":"`) + 13
		return body[i : i+32]
	}
	c, b := get("a", "/v1/acquire")
	if c != 200 {
		t.Fatalf("acquire: %d %s", c, b)
	}
	sid := id(b)
	get("a", "/v1/acquire")
	if c, _ := get("a", "/v1/acquire"); c != 429 {
		t.Fatalf("session limit: %d", c)
	}
	if c, b := get("a", "/v1/limits"); c != 200 || !strings.Contains(b, `"allowedBrowserAcquisitions":0`) {
		t.Fatalf("limits: %d %s", c, b)
	}
	// another tenant cannot connect to my session
	if c, _ := get("b", "/v1/connectDevtools?browser_session="+sid); c != 404 {
		t.Fatalf("cross-tenant connect: %d", c)
	}
	// connect: raw WebSocket upgrade through the bridge, bytes echo back
	conn, err := net.Dial("tcp", strings.TrimPrefix(srv.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.Write([]byte("GET /v1/connectDevtools?browser_session=" + sid + " HTTP/1.1\r\nHost: x\r\nX-Tok: a\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\nSec-WebSocket-Version: 13\r\n\r\n"))
	br := bufio.NewReader(conn)
	line, _ := br.ReadString('\n')
	if !strings.Contains(line, "101") {
		t.Fatalf("handshake: %q", line)
	}
	for l, _ := br.ReadString('\n'); l != "\r\n"; l, _ = br.ReadString('\n') {
	}
	conn.Write([]byte("hello-cdp"))
	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	echo := make([]byte, 9)
	if _, err := br.Read(echo); err != nil || string(echo) != "hello-cdp" {
		t.Fatalf("bridge: %q %v", echo, err)
	}
	if strings.Contains(seen, "Bearer") || strings.Contains(seen, "X-Binding") || !strings.Contains(seen, "token=provider-secret") {
		t.Fatalf("what the provider saw: %q (the tenant's token must not reach it; its own token must)", seen)
	}
	// a session can be connected once; ending the connection frees the slot
	if c, _ := get("a", "/v1/connectDevtools?browser_session="+sid); c != 404 {
		t.Fatalf("second connect: %d", c)
	}
	conn.Close()
	time.Sleep(200 * time.Millisecond)
	if c, _ := get("a", "/v1/acquire"); c != 200 {
		t.Fatalf("slot not freed: %d", c)
	}
	if c, _ := get("", "/v1/acquire"); c != 401 {
		t.Fatalf("no token: %d", c)
	}
	// FromEnv refuses a shared Chrome without the explicit opt-in
	t.Setenv("BROWSER_CDP_URL", "http://127.0.0.1:9222")
	if FromEnv(h.Resolve) != nil {
		t.Fatal("shared Chrome accepted without BROWSER_ALLOW_SHARED=1")
	}
	t.Setenv("BROWSER_ALLOW_SHARED", "1")
	if FromEnv(h.Resolve) == nil {
		t.Fatal("shared Chrome refused with BROWSER_ALLOW_SHARED=1")
	}
}
