package cache

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

func suite(t *testing.T, s Store) {
	now := time.Now()
	run := strconv.FormatInt(now.UnixNano(), 36)
	h := Handler{Store: s, Resolve: func(tok string) (string, bool) { return "t-" + run + tok, tok != "" }, Now: func() time.Time { return now }}
	do := func(method, tok, ns, target, body string, hdr ...string) (int, http.Header, string) {
		r := httptest.NewRequest(method, "http://example.com"+target, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+tok)
		if ns != "" {
			r.Header.Set("cf-cache-namespace", ns)
		}
		for i := 0; i+1 < len(hdr); i += 2 {
			r.Header.Set(hdr[i], hdr[i+1])
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		b, _ := io.ReadAll(w.Result().Body)
		return w.Code, w.Result().Header, string(b)
	}
	resp := func(status, headers, body string) string {
		return "HTTP/1.1 " + status + "\r\n" + headers + "Content-Length: " + strconv.Itoa(len(body)) + "\r\n\r\n" + body
	}

	if c, hd, _ := do("GET", "a", "", "/x", ""); c != 504 || hd.Get("CF-Cache-Status") != "MISS" {
		t.Fatalf("miss: %d %v", c, hd)
	}
	put := resp("200 OK", "Cache-Control: public, max-age=60\r\nContent-Type: text/plain\r\nETag: \"v1\"\r\n", "hello world")
	if c, _, _ := do("PUT", "a", "", "/x", put); c != 204 {
		t.Fatalf("put: %d", c)
	}
	c, hd, body := do("GET", "a", "", "/x", "")
	if c != 200 || body != "hello world" || hd.Get("CF-Cache-Status") != "HIT" || hd.Get("Content-Type") != "text/plain" || hd.Get("Age") != "0" {
		t.Fatalf("hit: %d %q %v", c, body, hd)
	}
	if c, _, _ := do("GET", "a", "", "/x", "", "If-None-Match", `"v1"`); c != 304 {
		t.Fatalf("revalidation: %d", c)
	}
	if c, _, b := do("GET", "a", "", "/x", "", "Range", "bytes=6-10"); c != 206 || b != "world" {
		t.Fatalf("range: %d %q", c, b)
	}
	if c, _, _ := do("GET", "a", "other", "/x", ""); c != 504 {
		t.Fatalf("another namespace shares entries: %d", c)
	}
	if c, _, _ := do("GET", "b", "", "/x", ""); c != 504 {
		t.Fatalf("another tenant shares entries: %d", c)
	}
	if c, _, _ := do("GET", "a", "", "/x?q=1", ""); c != 504 {
		t.Fatalf("query string ignored: %d", c)
	}
	for name, r := range map[string]string{
		"no-store":   resp("200 OK", "Cache-Control: no-store\r\n", "x"),
		"private":    resp("200 OK", "Cache-Control: private, max-age=60\r\n", "x"),
		"set-cookie": resp("200 OK", "Cache-Control: max-age=60\r\nSet-Cookie: a=b\r\n", "x"),
		"no ttl":     resp("200 OK", "", "x"),
		"500":        resp("500 Oops", "Cache-Control: max-age=60\r\n", "x"),
	} {
		if c, _, _ := do("PUT", "a", "", "/refused-"+strings.ReplaceAll(name, " ", "-"), r); c != 413 {
			t.Errorf("%s was stored: %d", name, c)
		}
	}
	now = now.Add(61 * time.Second) // past max-age
	if c, _, _ := do("GET", "a", "", "/x", ""); c != 504 {
		t.Fatalf("expired entry served: %d", c)
	}
	do("PUT", "a", "", "/y", resp("200 OK", "Cache-Control: s-maxage=100, max-age=1\r\n", "y"))
	now = now.Add(50 * time.Second)
	if c, _, b := do("GET", "a", "", "/y", ""); c != 200 || b != "y" {
		t.Fatalf("s-maxage not preferred: %d", c)
	}
	if c, _, _ := do("PURGE", "a", "", "/y", ""); c != 200 {
		t.Fatalf("purge: %d", c)
	}
	if c, _, _ := do("PURGE", "a", "", "/y", ""); c != 404 {
		t.Fatalf("purge of a missing entry: %d", c)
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

func put(t *testing.T, s Store, tenant, key string, size int) error {
	t.Helper()
	return s.Put(tenant, key, &Entry{Status: 200, Header: http.Header{}, Body: make([]byte, size), Stored: 1, Expires: time.Now().Add(time.Hour).UnixMilli()})
}

// A tenant that fills its quota evicts only its own entries.
func TestMemoryTenantsAreIsolated(t *testing.T) {
	s := NewMemory()
	defer s.Close()
	s.MaxEntries = 50
	if err := put(t, s, "b", "keep", 10); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 500; i++ { // A writes ten times its quota
		if err := put(t, s, "a", "k"+strconv.Itoa(i), 10); err != nil {
			t.Fatal(err)
		}
	}
	if e, _ := s.Get("b", "keep"); e == nil {
		t.Fatal("tenant A's writes evicted tenant B's entry")
	}
	if e, _ := s.Get("a", "k0"); e != nil {
		t.Fatal("A's oldest entry should have been evicted by A's own writes")
	}
	if e, _ := s.Get("a", "k499"); e == nil {
		t.Fatal("A's newest entry is missing")
	}
	if n := s.tenants["a"].l.Len(); n != 50 {
		t.Fatalf("A holds %d entries, quota is 50", n)
	}
}

// The byte caps hold: per tenant, per entry, and globally.
func TestMemoryByteCaps(t *testing.T) {
	s := NewMemory()
	defer s.Close()
	s.MaxBytes, s.MaxEntry, s.GlobalBytes = 1<<20, 512<<10, 2300<<10
	for i := 0; i < 20; i++ {
		if err := put(t, s, "a", "k"+strconv.Itoa(i), 300<<10); err != nil {
			t.Fatal(err)
		}
	}
	if b := s.tenants["a"].bytes; b > 1<<20 {
		t.Fatalf("tenant holds %d bytes, cap %d", b, 1<<20)
	}
	if err := put(t, s, "a", "huge", 600<<10); err != ErrTooBig {
		t.Fatalf("an entry above MaxEntry was accepted: %v", err)
	}
	// others' writes never evict B, and the global total stays under its cap
	put(t, s, "b", "b1", 300<<10)
	for i := 0; i < 20; i++ {
		put(t, s, "a", "more"+strconv.Itoa(i), 300<<10)
		put(t, s, "c", "c"+strconv.Itoa(i), 300<<10)
	}
	if s.total > s.GlobalBytes {
		t.Fatalf("global cap exceeded: %d > %d", s.total, s.GlobalBytes)
	}
	if e, _ := s.Get("b", "b1"); e == nil {
		t.Fatal("tenant B was evicted by others' writes")
	}
	// fair share: a full store makes room for a new tenant from the tenants above their share
	s2 := NewMemory()
	defer s2.Close()
	s2.GlobalBytes = 100 << 10
	for i := 0; i < 3; i++ {
		put(t, s2, "heavy", "k"+strconv.Itoa(i), 20<<10) // ~60 KiB
	}
	put(t, s2, "light", "k", 10<<10) // ~10 KiB, below any share
	if err := put(t, s2, "new", "k", 30<<10); err != nil {
		t.Fatalf("a full store refused a new tenant instead of making room: %v", err)
	}
	if e, _ := s2.Get("new", "k"); e == nil {
		t.Fatal("the new tenant's entry is missing")
	}
	if e, _ := s2.Get("light", "k"); e == nil {
		t.Fatal("a tenant within its share lost an entry to another tenant's write")
	}
	if e, _ := s2.Get("heavy", "k0"); e != nil {
		t.Fatal("the tenant above its share should have given way")
	}
	if s2.total > s2.GlobalBytes {
		t.Fatalf("over the global cap: %d", s2.total)
	}
	s3 := NewMemory()
	defer s3.Close()
	s3.GlobalBytes = 100 << 10
	// Put runs no full sweep: the background ticker does that
	before := s3.sweeps
	put(t, s3, "b", "live", 40<<10)
	put(t, s3, "c", "k", 40<<10)
	put(t, s3, "d", "k", 40<<10)
	if s3.sweeps != before {
		t.Fatalf("Put ran %d full sweeps", s3.sweeps-before)
	}
	// a periodic or manual sweep drops expired entries
	s3.Put("a", "stale", &Entry{Body: []byte("x"), Header: http.Header{}, Expires: time.Now().Add(-time.Second).UnixMilli()})
	s3.Sweep(time.Now())
	if _, ok := s3.tenants["a"]; ok {
		t.Fatal("sweep left an empty tenant behind")
	}
	// an entry above the per-entry cap is refused whatever else happens
	if err := put(t, s3, "c", "huge", 2<<20); err != ErrTooBig {
		t.Fatalf("oversized entry: %v", err)
	}
}

// A tenant within its fair share keeps every entry while others write far past the global cap.
func TestMemoryFairShare(t *testing.T) {
	s := NewMemory()
	defer s.Close()
	s.GlobalBytes, s.MaxBytes = 1000<<10, 600<<10
	for i := 0; i < 3; i++ {
		put(t, s, "small", "k"+strconv.Itoa(i), 50<<10) // ~150 KiB, well under a third of 1000 KiB
	}
	for i := 0; i < 200; i++ {
		put(t, s, "a", "k"+strconv.Itoa(i), 30<<10)
		put(t, s, "c", "k"+strconv.Itoa(i), 30<<10)
	}
	for i := 0; i < 3; i++ {
		if e, _ := s.Get("small", "k"+strconv.Itoa(i)); e == nil {
			t.Fatalf("a tenant within its share lost k%d", i)
		}
	}
	if s.total > s.GlobalBytes {
		t.Fatalf("over the global cap: %d", s.total)
	}
	// an over-share tenant is evicted for a newcomer
	s2 := NewMemory()
	defer s2.Close()
	s2.GlobalBytes = 1000 << 10
	for i := 0; i < 30; i++ {
		put(t, s2, "hog", "k"+strconv.Itoa(i), 30<<10) // ~900 KiB
	}
	for i := 0; i < 5; i++ {
		if err := put(t, s2, "newcomer", "k"+strconv.Itoa(i), 30<<10); err != nil {
			t.Fatalf("newcomer refused: %v", err)
		}
	}
	if s2.tenants["newcomer"].l.Len() != 5 {
		t.Fatalf("newcomer holds %d entries, want 5", s2.tenants["newcomer"].l.Len())
	}
	if n := s2.tenants["hog"].l.Len(); n >= 30 || s2.total > s2.GlobalBytes { // it gave way, only as much as needed
		t.Fatalf("hog holds %d entries, total %d", n, s2.total)
	}
	// nothing evictable: every other tenant is within its share and the writer has nothing
	s3 := NewMemory()
	defer s3.Close()
	s3.GlobalBytes = 100 << 10
	put(t, s3, "a", "k", 30<<10)
	put(t, s3, "b", "k", 30<<10)
	if err := put(t, s3, "c", "k", 60<<10); err != ErrTooBig {
		t.Fatalf("expected ErrTooBig, got %v", err)
	}
	if e, _ := s3.Get("a", "k"); e == nil {
		t.Fatal("a tenant within its share was evicted")
	}
}

// On Valkey one tenant is bounded by its own entry and byte caps, whatever the others do.
func TestValkeyTenantBounds(t *testing.T) {
	addr := os.Getenv("VALKEY_ADDR")
	if addr == "" {
		t.Skip("VALKEY_ADDR not set")
	}
	s := NewValkey(addr, os.Getenv("VALKEY_PASSWORD"))
	s.MaxEntries, s.MaxBytes = 5, 100<<10
	run := strconv.FormatInt(time.Now().UnixNano(), 36)
	a, b := "a"+run, "b"+run
	ttl := func(i int) int64 { return time.Now().Add(time.Hour + time.Duration(i)*time.Second).UnixMilli() }
	put2 := func(tenant, key string, size, i int) {
		t.Helper()
		if err := s.Put(tenant, key, &Entry{Status: 200, Header: http.Header{}, Body: make([]byte, size), Stored: 1, Expires: ttl(i)}); err != nil {
			t.Fatal(err)
		}
	}
	put2(b, "mine", 10, 0)
	for i := 0; i < 30; i++ { // far past A's entry cap
		put2(a, "k"+strconv.Itoa(i), 10, i)
	}
	held := 0
	for i := 0; i < 30; i++ {
		if e, _ := s.Get(a, "k"+strconv.Itoa(i)); e != nil {
			held++
		}
	}
	if held != 5 {
		t.Fatalf("tenant A holds %d entries, cap is 5", held)
	}
	if e, _ := s.Get(a, "k0"); e != nil {
		t.Fatal("A's soonest-to-expire entry should have been evicted by A's own writes")
	}
	if e, _ := s.Get(b, "mine"); e == nil {
		t.Fatal("tenant A's flood evicted tenant B")
	}
	// the byte cap: 100 KiB holds one 60 KiB entry at a time
	for i := 0; i < 4; i++ {
		put2(a, "big"+strconv.Itoa(i), 60<<10, 100+i)
	}
	if e, _ := s.Get(a, "big3"); e == nil {
		t.Fatal("newest big entry missing")
	}
	if e, _ := s.Get(a, "big2"); e != nil {
		t.Fatal("byte cap not enforced")
	}
	if err := s.Put(a, "huge", &Entry{Body: make([]byte, 200<<10), Header: http.Header{}, Expires: ttl(0)}); err != ErrTooBig {
		t.Fatalf("an entry over MaxBytes: %v", err)
	}
	// expired entries leave the accounting on the next Put
	s.Put(b, "short", &Entry{Body: []byte("x"), Header: http.Header{}, Expires: time.Now().Add(60 * time.Millisecond).UnixMilli()})
	time.Sleep(120 * time.Millisecond)
	put2(b, "after", 10, 0)
	if n, _ := s.c.Do([]string{"HEXISTS", "cache:s:" + b, "short"}); n[0].(int64) != 0 {
		t.Fatal("an expired entry is still in the accounting")
	}
	// the cap counts stored bytes: a 90 KiB body is 120 KiB once base64'd, over the 100 KiB cap
	if err := s.Put(a, "encoded", &Entry{Status: 200, Header: http.Header{}, Body: make([]byte, 90<<10), Stored: 1, Expires: ttl(200)}); err != ErrTooBig {
		t.Fatalf("encoded size over the cap should be refused, got %v", err)
	}
}
