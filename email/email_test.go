package email

import (
	"bufio"
	"net"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeSMTP is a minimal SMTP server that records what it is given.
type fakeSMTP struct {
	addr string
	mu   sync.Mutex
	got  []string // "MAIL FROM", "RCPT TO" lines and the data of each message
	data string
}

func startSMTP(t *testing.T) *fakeSMTP {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeSMTP{addr: l.Addr().String()}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				r := bufio.NewReader(c)
				say := func(s string) { c.Write([]byte(s + "\r\n")) }
				say("220 fake ESMTP")
				for {
					line, err := r.ReadString('\n')
					if err != nil {
						return
					}
					line = strings.TrimRight(line, "\r\n")
					switch cmd := strings.ToUpper(line); {
					case strings.HasPrefix(cmd, "EHLO"):
						say("250 fake")
					case strings.HasPrefix(cmd, "MAIL FROM"), strings.HasPrefix(cmd, "RCPT TO"):
						f.mu.Lock()
						f.got = append(f.got, line)
						f.mu.Unlock()
						say("250 ok")
					case cmd == "DATA":
						say("354 go")
						var b strings.Builder
						for {
							l, _ := r.ReadString('\n')
							if l == ".\r\n" {
								break
							}
							b.WriteString(l)
						}
						f.mu.Lock()
						f.data = b.String()
						f.mu.Unlock()
						say("250 queued")
					case cmd == "QUIT":
						say("221 bye")
						return
					default:
						say("250 ok")
					}
				}
			}()
		}
	}()
	return f
}

func send(h *Handler, tok, body string, hdr ...string) (int, string) {
	r := httptest.NewRequest("POST", "/send", strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+tok)
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Code, w.Body.String()
}

func TestSend(t *testing.T) {
	smtpd := startSMTP(t)
	h := &Handler{Sender: SMTP{"smtp://" + smtpd.addr}, FromDomains: []string{"example.com"}, DailyLimit: 5,
		Resolve: func(tok string) (string, bool) { return "t-" + tok, tok != "" }, Now: func() time.Time { return time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC) }}

	c, b := send(h, "a", `{"from":{"email":"hi@example.com","name":"Hi"},"to":[{"email":"you@there.org"}],"bcc":[{"email":"audit@there.org"}],"subject":"Grüße","text":"plain","html":"<b>rich</b>","headers":{"X-Tag":"demo"}}`)
	if c != 200 || !strings.Contains(b, "messageId") || !strings.Contains(b, "@example.com") {
		t.Fatalf("send: %d %s", c, b)
	}
	smtpd.mu.Lock()
	got, data := strings.Join(smtpd.got, "|"), smtpd.data
	smtpd.mu.Unlock()
	if !strings.Contains(got, "MAIL FROM:<hi@example.com>") || !strings.Contains(got, "RCPT TO:<you@there.org>") || !strings.Contains(got, "RCPT TO:<audit@there.org>") {
		t.Fatalf("envelope: %s", got)
	}
	for _, want := range []string{"From: \"Hi\" <hi@example.com>", "To: <you@there.org>", "Subject: =?utf-8?q?Gr=C3=BC=C3=9Fe?=", "X-Tag: demo", "multipart/alternative", "Content-Type: text/html; charset=utf-8"} {
		if !strings.Contains(data, want) {
			t.Errorf("message lacks %q:\n%s", want, data)
		}
	}
	if strings.Contains(data, "audit@there.org") {
		t.Error("Bcc leaked into the headers")
	}
	// raw MIME goes through untouched
	c, _ = send(h, "a", `{"from":{"email":"hi@example.com"},"to":[{"email":"you@there.org"}],"raw":"Subject: raw\r\n\r\nbody\r\n"}`)
	smtpd.mu.Lock()
	rawData := smtpd.data
	smtpd.mu.Unlock()
	if c != 200 || !strings.Contains(rawData, "Subject: raw") {
		t.Fatalf("raw: %d %q", c, rawData)
	}
	// binding restrictions
	ok := `{"from":{"email":"hi@example.com"},"to":[{"email":"you@there.org"}],"text":"x"}`
	if c, _ := send(h, "b", ok, "X-Allowed-Dest", "other@there.org"); c != 403 {
		t.Fatalf("destination allowlist: %d", c)
	}
	if c, _ := send(h, "b", ok, "X-Dest", "other@there.org"); c != 403 {
		t.Fatalf("fixed destination: %d", c)
	}
	if c, _ := send(h, "b", ok, "X-Allowed-Sender", "nope@example.com"); c != 403 {
		t.Fatalf("sender allowlist: %d", c)
	}
	// operator policy: a domain the platform is not set up to send as
	if c, b := send(h, "b", strings.ReplaceAll(ok, "example.com", "gmail.com")); c != 403 || !strings.Contains(b, "EMAIL_ALLOWED_FROM_DOMAINS") {
		t.Fatalf("sender domain policy: %d %s", c, b)
	}
	// header injection and bad addresses
	for _, bad := range []string{
		`{"from":{"email":"hi@example.com"},"to":[{"email":"you@there.org"}],"subject":"x\r\nBcc: evil@x.org","text":"x"}`,
		`{"from":{"email":"hi@example.com"},"to":[{"email":"you@there.org\r\nRCPT TO:<x@y>"}],"text":"x"}`,
		`{"from":{"email":"hi@example.com","name":"a\r\nBcc: x@y.org"},"to":[{"email":"you@there.org"}],"text":"x"}`,
		`{"from":{"email":"hi@example.com"},"to":[{"email":"you@there.org"}],"text":"x","headers":{"Bcc":"evil@x.org"}}`,
		`{"from":{"email":"hi@example.com"},"to":[{"email":"you@there.org"}],"text":"x","headers":{"X-A":"v\r\nBcc: e@x.org"}}`,
	} {
		if c, _ := send(h, "b", bad); c != 400 {
			t.Errorf("accepted %.80s: %d", bad, c)
		}
	}
	// daily limit per tenant: tenant "c" has 5 recipients a day
	for i := 0; i < 5; i++ {
		if c, b := send(h, "c", ok); c != 200 {
			t.Fatalf("message %d: %d %s", i, c, b)
		}
	}
	if c, _ := send(h, "c", ok); c != 429 {
		t.Fatalf("daily limit: %d", c)
	}
	if c, _ := send(h, "d", ok); c != 200 {
		t.Fatalf("another tenant shares the limit: %d", c)
	}
	if c, _ := send(h, "", ok); c != 401 {
		t.Fatalf("no token: %d", c)
	}
}
