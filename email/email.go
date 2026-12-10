// Package email implements the Workers send_email binding: it checks a message against the
// binding's allowed addresses and the operator's sender policy, then hands it to an SMTP
// server (SMTP_URL). Workers never see the SMTP credentials.
package email

import (
	"bytes"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Sender delivers one message.
type Sender interface {
	Send(from string, to []string, msg []byte) error
}

// SMTP sends through an SMTP server given as smtp://[user:pass@]host[:port] (STARTTLS when
// offered, required unless the server is on a loopback or private address) or
// smtps://... (implicit TLS).
type SMTP struct{ URL string }

func (s SMTP) Send(from string, to []string, msg []byte) error {
	u, err := url.Parse(s.URL)
	if err != nil || u.Hostname() == "" {
		return errors.New("SMTP_URL is not a valid smtp:// or smtps:// URL")
	}
	port := u.Port()
	if port == "" {
		port = map[string]string{"smtp": "25", "smtps": "465"}[u.Scheme]
	}
	addr := net.JoinHostPort(u.Hostname(), port)
	var c *smtp.Client
	if u.Scheme == "smtps" {
		conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 10 * time.Second}, "tcp", addr, &tls.Config{ServerName: u.Hostname()})
		if err != nil {
			return err
		}
		if c, err = smtp.NewClient(conn, u.Hostname()); err != nil {
			return err
		}
	} else {
		conn, err := net.DialTimeout("tcp", addr, 10*time.Second)
		if err != nil {
			return err
		}
		if c, err = smtp.NewClient(conn, u.Hostname()); err != nil {
			return err
		}
		if ok, _ := c.Extension("STARTTLS"); ok {
			if err := c.StartTLS(&tls.Config{ServerName: u.Hostname()}); err != nil {
				return err
			}
		} else if ip := net.ParseIP(u.Hostname()); !(u.Hostname() == "localhost" || ip != nil && (ip.IsLoopback() || ip.IsPrivate())) {
			return errors.New("the SMTP server does not offer STARTTLS; refusing to send in clear text")
		}
	}
	defer c.Close()
	if u.User != nil {
		pw, _ := u.User.Password()
		if err := c.Auth(smtp.PlainAuth("", u.User.Username(), pw, u.Hostname())); err != nil {
			return err
		}
	}
	if err := c.Mail(from); err != nil {
		return err
	}
	for _, r := range to {
		if err := c.Rcpt(r); err != nil {
			return err
		}
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

// Handler serves POST /send. workerd injects X-Dest, X-Allowed-Dest and X-Allowed-Sender
// from the binding's config (comma-separated, empty = unrestricted by that binding).
type Handler struct {
	Sender       Sender
	Resolve      func(token string) (tenant string, ok bool)
	FromDomains  []string // operator policy: sender domains the platform may send as (empty = none, unless AllowAnyFrom)
	AllowAnyFrom bool
	DailyLimit   int // messages per tenant per UTC day, default 100
	Now          func() time.Time

	mu    sync.Mutex
	count map[string]int
	day   string
}

// FromEnv reads SMTP_URL, EMAIL_ALLOWED_FROM_DOMAINS (comma list), EMAIL_ALLOW_ANY_FROM=1 (local
// development) and EMAIL_DAILY_LIMIT. It returns nil when SMTP_URL is unset.
func FromEnv(resolve func(string) (string, bool)) *Handler {
	u := os.Getenv("SMTP_URL")
	if u == "" {
		return nil
	}
	h := &Handler{Sender: SMTP{u}, Resolve: resolve, AllowAnyFrom: os.Getenv("EMAIL_ALLOW_ANY_FROM") == "1"}
	for _, d := range strings.Split(os.Getenv("EMAIL_ALLOWED_FROM_DOMAINS"), ",") {
		if d = strings.ToLower(strings.TrimSpace(d)); d != "" {
			h.FromDomains = append(h.FromDomains, d)
		}
	}
	h.DailyLimit, _ = strconv.Atoi(os.Getenv("EMAIL_DAILY_LIMIT"))
	return h
}

type addr struct {
	Email string `json:"email"`
	Name  string `json:"name"`
}

type message struct {
	From    addr              `json:"from"`
	To      []addr            `json:"to"`
	Cc      []addr            `json:"cc"`
	Bcc     []addr            `json:"bcc"`
	ReplyTo *addr             `json:"replyTo"`
	Subject string            `json:"subject"`
	Text    string            `json:"text"`
	HTML    string            `json:"html"`
	Headers map[string]string `json:"headers"`
	Raw     *string           `json:"raw"` // a complete RFC 5322 message; from and to are the envelope
}

func fail(w http.ResponseWriter, code int, msg string) { http.Error(w, msg, code) }

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	tenant, ok := h.Resolve(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	if !ok || r.Method != "POST" || r.URL.Path != "/send" {
		fail(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var m message
	if json.NewDecoder(io.LimitReader(r.Body, 40<<20)).Decode(&m) != nil {
		fail(w, http.StatusBadRequest, "bad request")
		return
	}
	var envTo []string
	for _, l := range [][]addr{m.To, m.Cc, m.Bcc} {
		for _, a := range l {
			envTo = append(envTo, a.Email)
		}
	}
	if len(envTo) == 0 || len(envTo) > 50 {
		fail(w, http.StatusBadRequest, "a message needs 1 to 50 recipients")
		return
	}
	for _, e := range append([]string{m.From.Email}, envTo...) {
		if _, err := mail.ParseAddress(e); err != nil || strings.ContainsAny(e, "\r\n<>") {
			fail(w, http.StatusBadRequest, "invalid address "+strconv.Quote(e))
			return
		}
	}
	// binding config
	allowedDest := splitList(r.Header.Get("X-Allowed-Dest"))
	if d := r.Header.Get("X-Dest"); d != "" {
		allowedDest = []string{d}
	}
	for _, to := range envTo {
		if allowedDest != nil && !contains(allowedDest, to) {
			fail(w, http.StatusForbidden, "email to "+to+" not allowed")
			return
		}
	}
	if as := splitList(r.Header.Get("X-Allowed-Sender")); as != nil && !contains(as, m.From.Email) {
		fail(w, http.StatusForbidden, "email from "+m.From.Email+" not allowed")
		return
	}
	// operator policy
	domain := strings.ToLower(m.From.Email[strings.LastIndex(m.From.Email, "@")+1:])
	if !h.AllowAnyFrom && !contains(h.FromDomains, domain) {
		fail(w, http.StatusForbidden, "this platform does not send mail from "+domain+" (the operator lists allowed sender domains in EMAIL_ALLOWED_FROM_DOMAINS)")
		return
	}
	if !h.take(tenant, len(envTo)) {
		fail(w, http.StatusTooManyRequests, "daily email limit reached")
		return
	}
	var body []byte
	id := "<" + randHex(12) + "@" + domain + ">"
	if m.Raw != nil {
		if len(*m.Raw) > 25<<20 {
			fail(w, http.StatusRequestEntityTooLarge, "message too large")
			return
		}
		// The envelope sender was checked above; the headers a recipient sees must say the same.
		if err := rawFromMatches(*m.Raw, m.From.Email); err != nil {
			fail(w, http.StatusBadRequest, err.Error())
			return
		}
		body = []byte(*m.Raw)
	} else {
		var err error
		if body, err = build(m, id, h.now()); err != nil {
			fail(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if err := h.Sender.Send(m.From.Email, envTo, body); err != nil {
		fail(w, http.StatusBadGateway, "SMTP: "+err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"messageId": id})
}

func (h *Handler) now() time.Time {
	if h.Now != nil {
		return h.Now()
	}
	return time.Now()
}

// take counts n recipients against the tenant's daily limit.
func (h *Handler) take(tenant string, n int) bool {
	limit := h.DailyLimit
	if limit <= 0 {
		limit = 100
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	day := h.now().UTC().Format("2006-01-02")
	if h.day != day {
		h.day, h.count = day, map[string]int{}
	}
	if h.count[tenant]+n > limit {
		return false
	}
	h.count[tenant] += n
	return true
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if strings.EqualFold(x, s) {
			return true
		}
	}
	return false
}

func randHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func header(a addr) (string, error) {
	if strings.ContainsAny(a.Name, "\r\n") {
		return "", errors.New("invalid display name")
	}
	return (&mail.Address{Name: a.Name, Address: a.Email}).String(), nil
}

// build makes an RFC 5322 message: text and/or html (multipart/alternative with both),
// UTF-8 everywhere, Bcc left out of the headers.
func build(m message, id string, now time.Time) ([]byte, error) {
	if m.Text == "" && m.HTML == "" {
		return nil, errors.New("a message needs text or html")
	}
	if strings.ContainsAny(m.Subject, "\r\n") {
		return nil, errors.New("invalid subject")
	}
	var b bytes.Buffer
	put := func(k, v string) { fmt.Fprintf(&b, "%s: %s\r\n", k, v) }
	from, err := header(m.From)
	if err != nil {
		return nil, err
	}
	put("From", from)
	list := func(name string, l []addr) error {
		if len(l) == 0 {
			return nil
		}
		var parts []string
		for _, a := range l {
			h, err := header(a)
			if err != nil {
				return err
			}
			parts = append(parts, h)
		}
		put(name, strings.Join(parts, ", "))
		return nil
	}
	if err := list("To", m.To); err != nil {
		return nil, err
	}
	if err := list("Cc", m.Cc); err != nil {
		return nil, err
	}
	if m.ReplyTo != nil {
		h, err := header(*m.ReplyTo)
		if err != nil {
			return nil, err
		}
		put("Reply-To", h)
	}
	put("Subject", mime.QEncoding.Encode("utf-8", m.Subject))
	put("Date", now.UTC().Format(time.RFC1123Z))
	put("Message-ID", id)
	put("MIME-Version", "1.0")
	keys := make([]string, 0, len(m.Headers))
	for k := range m.Headers {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		v := m.Headers[k]
		if k == "" || strings.ContainsAny(k, "\r\n: \t") || strings.ContainsAny(v, "\r\n") {
			return nil, errors.New("invalid header " + strconv.Quote(k))
		}
		switch strings.ToLower(k) { // headers that must stay under the platform's control
		case "from", "to", "cc", "bcc", "subject", "date", "message-id", "mime-version", "content-type", "content-transfer-encoding", "return-path", "received":
			return nil, errors.New("header " + k + " cannot be set")
		}
		put(k, mime.QEncoding.Encode("utf-8", v))
	}
	part := func(ct, content string) string {
		return "Content-Type: " + ct + "; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\n" + wrap(base64.StdEncoding.EncodeToString([]byte(content)))
	}
	switch {
	case m.Text != "" && m.HTML != "":
		bd := "dply-" + randHex(8)
		put("Content-Type", `multipart/alternative; boundary="`+bd+`"`)
		b.WriteString("\r\n--" + bd + "\r\n" + part("text/plain", m.Text) + "\r\n--" + bd + "\r\n" + part("text/html", m.HTML) + "\r\n--" + bd + "--\r\n")
	case m.HTML != "":
		b.WriteString(part("text/html", m.HTML))
	default:
		b.WriteString(part("text/plain", m.Text))
	}
	return b.Bytes(), nil
}

func wrap(s string) string {
	var b strings.Builder
	for len(s) > 76 {
		b.WriteString(s[:76] + "\r\n")
		s = s[76:]
	}
	return b.String() + s + "\r\n"
}

// rawFromMatches requires the raw message to have exactly one From address, equal to want, and
// a Sender (if any) equal to it, so raw MIME cannot spoof another identity. Header lines must end
// in CRLF (a bare CR or LF could end the headers for Go but not for the SMTP server, or the other
// way), at most 998 bytes, with no control characters but tab, and Resent-* headers, which name
// another sender, are refused.
func rawFromMatches(raw, want string) error {
	end := strings.Index(raw, "\r\n\r\n")
	if end < 0 {
		return errors.New("raw message: headers must end with a blank line, every line ending in CRLF")
	}
	if hdr := raw[:end+2]; strings.Count(hdr, "\r") != strings.Count(hdr, "\r\n") || strings.Count(hdr, "\n") != strings.Count(hdr, "\r\n") {
		return errors.New("raw message: header lines must end in CRLF (no bare CR or LF)")
	}
	for _, line := range strings.Split(raw[:end], "\r\n") {
		if len(line) > 998 {
			return errors.New("raw message: header lines must be at most 998 bytes")
		}
		for i := 0; i < len(line); i++ {
			if c := line[i]; c < ' ' && c != '\t' || c == 0x7f {
				return errors.New("raw message: control characters are not allowed in headers")
			}
		}
	}
	msg, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		return errors.New("raw message: " + err.Error())
	}
	for k := range msg.Header {
		if strings.HasPrefix(strings.ToLower(k), "resent-") {
			return errors.New("raw message: " + k + " is not allowed")
		}
	}
	from, err := msg.Header.AddressList("From")
	if err != nil || len(msg.Header["From"]) != 1 || len(from) != 1 || !strings.EqualFold(from[0].Address, want) {
		return errors.New("raw message: the From header must be exactly " + want + " (the envelope sender)")
	}
	if len(msg.Header["Sender"]) > 0 {
		s, err := msg.Header.AddressList("Sender")
		if err != nil || len(msg.Header["Sender"]) != 1 || len(s) != 1 || !strings.EqualFold(s[0].Address, want) {
			return errors.New("raw message: the Sender header must be " + want + " or absent")
		}
	}
	return nil
}
