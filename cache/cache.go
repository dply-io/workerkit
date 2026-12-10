// Package cache implements the Workers Cache API (caches.default, caches.open) behind
// workerd's cacheApiOutbound: match is a GET of the cached URL, put a PUT whose body is the
// serialized HTTP response, delete a PURGE. Entries live in memory or Valkey, per tenant.
package cache

import (
	"bufio"
	"bytes"
	"container/list"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dply-io/workerkit/internal/resp"
)

// Entry is a stored response.
type Entry struct {
	Status  int         `json:"status"`
	Header  http.Header `json:"header"`
	Body    []byte      `json:"body"`
	Stored  int64       `json:"stored"`  // ms
	Expires int64       `json:"expires"` // ms
}

// ErrTooBig is returned by Put when the entry cannot be stored within the limits.
var ErrTooBig = errors.New("cache entry too large or cache full")

// Store keeps entries until they expire. Every call names the tenant: a store must never let
// one tenant's writes push out another tenant's entries.
type Store interface {
	Get(tenant, key string) (*Entry, error) // nil when absent or expired
	Put(tenant, key string, e *Entry) error
	Delete(tenant, key string) (bool, error)
	MaxBody() int // largest response body the store takes
}

// Memory is a Store in process memory. Each tenant has its own LRU capped in entries and
// bytes, and a Put only ever evicts the writing tenant's own entries; a global byte cap is
// a backstop that refuses writes (it never evicts someone else's data).
type Memory struct {
	MaxEntries  int // per tenant, default 1000
	MaxBytes    int // per tenant, default 16 MiB
	GlobalBytes int // all tenants, default 256 MiB
	MaxEntry    int // largest body, default 1 MiB

	mu      sync.Mutex
	tenants map[string]*lru
	total   int
	sweeps  int // full sweeps run (tests check Put does not run one)
	stop    chan struct{}
}

type lru struct {
	l     *list.List // front = most recently used
	items map[string]*list.Element
	bytes int
}

type item struct {
	key  string
	e    *Entry
	size int
}

// NewMemory returns a store that sweeps expired entries every minute until Close.
func NewMemory() *Memory {
	s := &Memory{MaxEntries: 1000, MaxBytes: 16 << 20, GlobalBytes: 256 << 20, MaxEntry: 1 << 20, tenants: map[string]*lru{}, stop: make(chan struct{})}
	go func() {
		t := time.NewTicker(time.Minute)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				s.Sweep(time.Now())
			case <-s.stop:
				return
			}
		}
	}()
	return s
}

// Close stops the sweeper.
func (s *Memory) Close() {
	select {
	case <-s.stop:
	default:
		close(s.stop)
	}
}

// Sweep drops every entry that expired before now, in every tenant.
func (s *Memory) Sweep(now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sweepLocked(now.UnixMilli())
}

func (s *Memory) sweepLocked(ms int64) {
	s.sweeps++
	for name, t := range s.tenants {
		for el := t.l.Back(); el != nil; {
			prev := el.Prev()
			if el.Value.(*item).e.Expires <= ms {
				s.total -= t.remove(el)
			}
			el = prev
		}
		if t.l.Len() == 0 {
			delete(s.tenants, name)
		}
	}
}

func (s *Memory) MaxBody() int { return s.MaxEntry }

func (t *lru) remove(el *list.Element) int {
	it := el.Value.(*item)
	t.l.Remove(el)
	delete(t.items, it.key)
	t.bytes -= it.size
	return it.size
}

func (s *Memory) Get(tenant, key string) (*Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := s.tenants[tenant]
	if t == nil {
		return nil, nil
	}
	el := t.items[key]
	if el == nil {
		return nil, nil
	}
	it := el.Value.(*item)
	if it.e.Expires <= time.Now().UnixMilli() {
		s.total -= t.remove(el)
		return nil, nil
	}
	t.l.MoveToFront(el)
	return it.e, nil
}

func (s *Memory) Put(tenant, key string, e *Entry) error {
	size := len(e.Body) + len(key) + 256
	for k, v := range e.Header {
		size += len(k)
		for _, x := range v {
			size += len(x)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(e.Body) > s.MaxEntry || size > s.MaxBytes {
		return ErrTooBig
	}
	t := s.tenants[tenant]
	if t == nil {
		t = &lru{l: list.New(), items: map[string]*list.Element{}}
		s.tenants[tenant] = t
	}
	if el := t.items[key]; el != nil {
		s.total -= t.remove(el)
	}
	for t.l.Len() > 0 && (t.l.Len() >= s.MaxEntries || t.bytes+size > s.MaxBytes) {
		s.total -= t.remove(t.l.Back()) // over the tenant's own quota: its own oldest goes
	}
	if s.total+size > s.GlobalBytes {
		// The store is full: fair share. A tenant's share is the global cap split between the tenants
		// that hold entries (and the writer), never more than MaxBytes. Only tenants above their share
		// give way, heaviest first; the writer evicts its own entries when it is above its share.
		n := 0
		for _, o := range s.tenants {
			if o.l.Len() > 0 {
				n++
			}
		}
		if t.l.Len() == 0 {
			n++ // the writer has nothing yet but takes a share
		}
		share := min(s.GlobalBytes/max(n, 1), s.MaxBytes)
		for s.total+size > s.GlobalBytes {
			if t.l.Len() > 0 && t.bytes+size > share {
				s.total -= t.remove(t.l.Back())
				continue
			}
			var heavy *lru // ponytail: O(tenants) scan, size-ordered heap if a host carries thousands
			for _, o := range s.tenants {
				if o != t && o.bytes > share && (heavy == nil || o.bytes > heavy.bytes) {
					heavy = o
				}
			}
			if heavy == nil {
				return ErrTooBig // every other tenant is within its share and the writer has nothing left to give
			}
			s.total -= heavy.remove(heavy.l.Back())
		}
	}
	t.items[key] = t.l.PushFront(&item{key, e, size})
	t.bytes += size
	s.total += size
	return nil
}

func (s *Memory) Delete(tenant, key string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := s.tenants[tenant]
	if t == nil || t.items[key] == nil {
		return false, nil
	}
	s.total -= t.remove(t.items[key])
	return true, nil
}

// Valkey stores each entry as one JSON string "cache:<tenant>/<key>" with a native expiry, and
// bounds each tenant: a sorted set "cache:i:<tenant>" (key scored by expiry) and a hash
// "cache:s:<tenant>" (key to size) let a Put prune expired entries and evict that tenant's own
// soonest-to-expire entries until its entry and byte caps hold. One tenant can therefore never
// use more than MaxEntries and MaxBytes; the server's total is tenants times that, so size
// maxmemory for it (docs/workers/cache.md).
type Valkey struct {
	MaxEntries int // per tenant, default 1000
	MaxBytes   int // per tenant, default 64 MiB

	c  *resp.Conn
	mu sync.Mutex // one engine process; serializes the read-modify-write of a tenant's accounting
}

func NewValkey(addr, password string) *Valkey {
	return &Valkey{MaxEntries: 1000, MaxBytes: 64 << 20, c: resp.New(addr, password)}
}

func (s *Valkey) MaxBody() int { return maxBody }

func (s *Valkey) Get(tenant, key string) (*Entry, error) {
	out, err := s.c.Do([]string{"GET", "cache:" + tenant + "/" + key})
	if err != nil || out[0] == nil {
		return nil, err
	}
	var e Entry
	return &e, json.Unmarshal(out[0].([]byte), &e)
}

func (s *Valkey) drop(tenant, key string) error {
	_, err := s.c.Do([]string{"DEL", "cache:" + tenant + "/" + key}, []string{"HDEL", "cache:s:" + tenant, key}, []string{"ZREM", "cache:i:" + tenant, key})
	return err
}

func (s *Valkey) Put(tenant, key string, e *Entry) error {
	ttl := e.Expires - time.Now().UnixMilli()
	if ttl < 1 {
		return nil
	}
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	size := len(b) + len(key) // what Valkey stores: base64 body and escaped headers, not the raw lengths
	if size > s.MaxBytes {
		return ErrTooBig
	}
	idx, szs := "cache:i:"+tenant, "cache:s:"+tenant
	s.mu.Lock()
	defer s.mu.Unlock()
	// expired entries leave the accounting, then the replaced key
	out, err := s.c.Do([]string{"ZRANGEBYSCORE", idx, "-inf", strconv.FormatInt(time.Now().UnixMilli(), 10)})
	if err != nil {
		return err
	}
	for _, k := range out[0].([]any) {
		if err := s.drop(tenant, string(k.([]byte))); err != nil {
			return err
		}
	}
	if err := s.drop(tenant, key); err != nil {
		return err
	}
	// this tenant's own soonest-to-expire entries make room
	for {
		out, err := s.c.Do([]string{"HVALS", szs})
		if err != nil {
			return err
		}
		used, n := 0, 0
		for _, v := range out[0].([]any) {
			x, _ := strconv.Atoi(string(v.([]byte)))
			used += x
			n++
		}
		if n+1 <= s.MaxEntries && used+size <= s.MaxBytes {
			break
		}
		old, err := s.c.Do([]string{"ZRANGE", idx, "0", "0"})
		if err != nil {
			return err
		}
		victims := old[0].([]any)
		if len(victims) == 0 {
			break // accounting is empty: nothing left to evict
		}
		if err := s.drop(tenant, string(victims[0].([]byte))); err != nil {
			return err
		}
	}
	_, err = s.c.Do(
		[]string{"SET", "cache:" + tenant + "/" + key, string(b), "PX", strconv.FormatInt(ttl, 10)},
		[]string{"HSET", szs, key, strconv.Itoa(size)},
		[]string{"ZADD", idx, strconv.FormatInt(e.Expires, 10), key})
	return err
}

func (s *Valkey) Delete(tenant, key string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out, err := s.c.Do([]string{"DEL", "cache:" + tenant + "/" + key}, []string{"HDEL", "cache:s:" + tenant, key}, []string{"ZREM", "cache:i:" + tenant, key})
	if err != nil {
		return false, err
	}
	return out[0].(int64) > 0, nil
}

const maxBody = 100 << 20

// Handler serves workerd's cache calls. The namespace of caches.open(name) arrives in the
// cf-cache-namespace header; the tenant comes from the bearer token.
type Handler struct {
	Store   Store
	Resolve func(token string) (tenant string, ok bool)
	Now     func() time.Time
}

func (h Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	tenant, ok := h.Resolve(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	now := time.Now
	if h.Now != nil {
		now = h.Now
	}
	key := r.Header.Get("cf-cache-namespace") + "/" + r.Host + r.URL.RequestURI()
	switch r.Method {
	case "GET", "HEAD":
		e, err := h.Store.Get(tenant, key)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if e != nil && e.Expires <= now().UnixMilli() {
			h.Store.Delete(tenant, key)
			e = nil
		}
		if e == nil {
			w.Header().Set("CF-Cache-Status", "MISS")
			w.WriteHeader(http.StatusGatewayTimeout) // workerd ignores the status and reads the header
			return
		}
		hd := w.Header()
		for k, v := range e.Header {
			hd[k] = v
		}
		hd.Set("CF-Cache-Status", "HIT")
		hd.Set("Age", strconv.FormatInt((now().UnixMilli()-e.Stored)/1000, 10))
		if notModified(r, e) {
			for _, k := range []string{"Content-Length", "Content-Type", "Content-Encoding"} {
				hd.Del(k)
			}
			w.WriteHeader(http.StatusNotModified)
			return
		}
		if e.Status == 200 && r.Header.Get("Range") != "" {
			http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(e.Body))
			return
		}
		hd.Set("Content-Length", strconv.Itoa(len(e.Body)))
		w.WriteHeader(e.Status)
		if r.Method != "HEAD" {
			w.Write(e.Body)
		}
	case "PUT":
		limit := int64(h.Store.MaxBody())
		res, err := http.ReadResponse(bufio.NewReader(io.LimitReader(r.Body, limit+(1<<16))), nil)
		if err != nil {
			http.Error(w, "bad response", http.StatusBadRequest)
			return
		}
		defer res.Body.Close()
		body, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
		if err != nil || int64(len(body)) > limit {
			http.Error(w, "too large", http.StatusRequestEntityTooLarge)
			return
		}
		ttl, ok := freshness(res.StatusCode, res.Header, now())
		if !ok || ttl <= 0 {
			w.WriteHeader(http.StatusRequestEntityTooLarge) // "Cache storage failed": the response is not cacheable
			return
		}
		res.Header.Del("Connection")
		res.Header.Del("Transfer-Encoding")
		e := &Entry{Status: res.StatusCode, Header: res.Header, Body: body, Stored: now().UnixMilli(), Expires: now().Add(ttl).UnixMilli()}
		if err := h.Store.Put(tenant, key, e); err != nil {
			if errors.Is(err, ErrTooBig) {
				w.WriteHeader(http.StatusRequestEntityTooLarge) // "Cache storage failed"
				return
			}
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case "PURGE":
		ok, err := h.Store.Delete(tenant, key)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if !ok {
			w.WriteHeader(http.StatusNotFound)
		}
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

var cacheableStatus = map[int]bool{200: true, 203: true, 204: true, 206: true, 300: true, 301: true, 308: true, 404: true, 405: true, 410: true, 414: true, 501: true}

// freshness says whether a response may be stored and for how long: not for Set-Cookie,
// no-store or private, and only with an explicit lifetime (s-maxage, max-age, Expires) or a
// Last-Modified to take 10% of, as a shared cache does.
func freshness(status int, h http.Header, now time.Time) (time.Duration, bool) {
	if !cacheableStatus[status] || h.Get("Set-Cookie") != "" {
		return 0, false
	}
	var maxAge, sMaxAge = -1, -1
	for _, d := range strings.Split(strings.ToLower(h.Get("Cache-Control")), ",") {
		d = strings.TrimSpace(d)
		switch {
		case d == "no-store" || d == "no-cache" || strings.HasPrefix(d, "private"):
			return 0, false
		case strings.HasPrefix(d, "max-age="):
			maxAge, _ = strconv.Atoi(strings.Trim(d[8:], `"`))
		case strings.HasPrefix(d, "s-maxage="):
			sMaxAge, _ = strconv.Atoi(strings.Trim(d[9:], `"`))
		}
	}
	switch {
	case sMaxAge >= 0:
		return time.Duration(sMaxAge) * time.Second, true
	case maxAge >= 0:
		return time.Duration(maxAge) * time.Second, true
	}
	if exp, err := http.ParseTime(h.Get("Expires")); err == nil {
		return exp.Sub(now), true
	}
	if lm, err := http.ParseTime(h.Get("Last-Modified")); err == nil {
		return min(now.Sub(lm)/10, 24*time.Hour), true
	}
	return 0, false
}

func notModified(r *http.Request, e *Entry) bool {
	if inm := r.Header.Get("If-None-Match"); inm != "" && e.Header.Get("ETag") != "" {
		if strings.TrimSpace(inm) == "*" {
			return true
		}
		for _, t := range strings.Split(inm, ",") {
			if strings.TrimPrefix(strings.TrimSpace(t), "W/") == strings.TrimPrefix(e.Header.Get("ETag"), "W/") {
				return true
			}
		}
	}
	if ims, err := http.ParseTime(r.Header.Get("If-Modified-Since")); err == nil {
		if lm, err := http.ParseTime(e.Header.Get("Last-Modified")); err == nil && !lm.After(ims) {
			return true
		}
	}
	return false
}
