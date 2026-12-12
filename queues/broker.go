package queues

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dply-io/workerkit/meter"
)

// Consumer is one worker's queue() subscription (a [[queues.consumers]] entry).
type Consumer struct {
	Tenant, Queue, Worker string
	MaxBatchSize          int // default 5
	MaxBatchTimeout       int // seconds, default 1
	MaxRetries            int // negative = unset (3); a message gets MaxRetries+1 attempts
	DeadLetterQueue       string
	RetryDelay            int // seconds
}

// Result is what a consumer's queue() handler returned (workerd's QueueResult).
type Result struct {
	Outcome    string `json:"outcome"`
	AckAll     bool   `json:"ackAll"`
	RetryBatch struct {
		Retry        bool `json:"retry"`
		DelaySeconds int  `json:"delaySeconds"`
	} `json:"retryBatch"`
	RetryMessages []struct {
		MsgID        string `json:"msgId"`
		DelaySeconds int    `json:"delaySeconds"`
	} `json:"retryMessages"`
	ExplicitAcks []string `json:"explicitAcks"`
}

// Host is what the broker needs from the worker host: who consumes what, and a way to
// run a consumer's queue() handler (waking the worker if it sleeps).
type Host interface {
	Consumers() []Consumer
	DeliverQueue(c Consumer, msgs []Msg) (Result, error)
}

// Broker owns the store and the delivery loop.
type Broker struct {
	Store   Store
	Host    Host
	Resolve func(token string) (tenant string, ok bool)
	Lease   time.Duration // how long a delivered batch may take before it is retried, default 2 min

	mu   sync.Mutex
	busy map[Key]bool
}

func New(store Store, h Host, resolve func(string) (string, bool)) *Broker {
	b := &Broker{Store: store, Host: h, Resolve: resolve, Lease: 2 * time.Minute, busy: map[Key]bool{}}
	go b.loop()
	return b
}

func (b *Broker) loop() {
	for range time.Tick(200 * time.Millisecond) {
		for _, c := range b.Host.Consumers() {
			k := Key{c.Tenant, c.Queue}
			b.mu.Lock()
			if b.busy[k] {
				b.mu.Unlock()
				continue
			}
			b.busy[k] = true
			b.mu.Unlock()
			go func() {
				defer func() { b.mu.Lock(); delete(b.busy, k); b.mu.Unlock() }()
				if err := b.deliver(c, time.Now()); err != nil {
					log.Printf("queue %s: %v", c.Queue, err)
				}
			}()
		}
	}
}

func orInt(v, def int) int {
	if v <= 0 {
		return def
	}
	return v
}

// deliver sends one batch if it is full or its oldest message has waited long enough.
func (b *Broker) deliver(c Consumer, now time.Time) error {
	k := Key{c.Tenant, c.Queue}
	size := min(orInt(c.MaxBatchSize, 5), 100)
	n, oldest, err := b.Store.Pending(k, now)
	if err != nil || n == 0 {
		return err
	}
	if n < size && now.Sub(oldest) < time.Duration(orInt(c.MaxBatchTimeout, 1))*time.Second {
		return nil
	}
	msgs, err := b.Store.Claim(k, size, now, now.Add(b.Lease))
	if err != nil || len(msgs) == 0 {
		return err
	}
	res, err := b.Host.DeliverQueue(c, msgs)
	if err != nil { // worker unreachable or crashed: every message failed this attempt
		log.Printf("queue %s: delivery failed: %v", c.Queue, err)
		res = Result{Outcome: "exception"}
	}
	return b.apply(c, msgs, res, time.Now())
}

// apply acks, retries or dead-letters each message of a delivered batch.
func (b *Broker) apply(c Consumer, msgs []Msg, res Result, now time.Time) error {
	k := Key{c.Tenant, c.Queue}
	retryAll := !res.AckAll && (res.RetryBatch.Retry || res.Outcome != "ok")
	retryDelay := map[string]int{}
	for _, r := range res.RetryMessages {
		retryDelay[r.MsgID] = r.DelaySeconds
	}
	acked := map[string]bool{}
	for _, id := range res.ExplicitAcks {
		acked[id] = true
	}
	maxAttempts := c.MaxRetries + 1
	if c.MaxRetries < 0 { // not set: Cloudflare's default is 3 retries
		maxAttempts = 4
	}
	for _, m := range msgs {
		d, retrying := retryDelay[m.ID]
		retrying = !res.AckAll && !acked[m.ID] && (retrying || retryAll)
		if !retrying {
			if err := b.Store.Ack(k, m.ID); err != nil {
				return err
			}
			continue
		}
		if m.Attempts >= maxAttempts {
			if c.DeadLetterQueue != "" {
				dm := m
				dm.Attempts = 0
				if err := b.Store.Enqueue(Key{c.Tenant, c.DeadLetterQueue}, dm, now); err != nil {
					return err
				}
			}
			if err := b.Store.Ack(k, m.ID); err != nil {
				return err
			}
			continue
		}
		if _, per := retryDelay[m.ID]; !per {
			d = res.RetryBatch.DelaySeconds
			if d == 0 {
				d = c.RetryDelay
			}
		}
		if err := b.Store.Retry(k, m.ID, now.Add(time.Duration(d)*time.Second)); err != nil {
			return err
		}
	}
	return nil
}

// newID is time-ordered (hex nanoseconds, then random), so messages due at the same
// millisecond come out of a sorted set in the order they went in.
func newID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return strconv.FormatInt(time.Now().UnixNano(), 16) + hex.EncodeToString(b)
}

// ServeHTTP is the producer side: POST /message and POST /batch, as workerd's queue
// binding sends them. X-Queue (injected by workerd) names the queue.
func (b *Broker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	tenant, ok := b.Resolve(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	queue := r.Header.Get("X-Queue")
	if !ok || queue == "" || r.Method != "POST" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	k := Key{tenant, queue}
	delay := 0
	if s := r.Header.Get("X-Msg-Delay-Secs"); s != "" {
		d, err := strconv.Atoi(s)
		if err != nil || d < 0 || d > 86400*12 {
			http.Error(w, "invalid X-Msg-Delay-Secs", http.StatusBadRequest)
			return
		}
		delay = d
	}
	now := time.Now()
	switch r.URL.Path {
	case "/message":
		body, err := io.ReadAll(io.LimitReader(r.Body, 128_001))
		if err != nil || len(body) > 128_000 {
			http.Error(w, "message exceeds the 128 KB limit", http.StatusRequestEntityTooLarge)
			return
		}
		ct := r.Header.Get("X-Msg-Fmt")
		if ct == "" {
			ct = "v8"
		}
		if ct != "text" && ct != "json" && ct != "bytes" && ct != "v8" {
			http.Error(w, "bad X-Msg-Fmt", http.StatusBadRequest)
			return
		}
		if err := b.Store.Enqueue(k, Msg{ID: newID(), Timestamp: now.UnixMilli(), ContentType: ct, Body: body}, now.Add(time.Duration(delay)*time.Second)); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		meter.Add(r, "queue.messages", 1)
	case "/batch":
		var req struct {
			Messages []struct {
				ContentType string `json:"contentType"`
				DelaySecs   *int   `json:"delaySecs"`
				Body        string `json:"body"` // base64
			} `json:"messages"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&req); err != nil || len(req.Messages) == 0 || len(req.Messages) > 100 {
			http.Error(w, "bad batch", http.StatusBadRequest)
			return
		}
		for _, m := range req.Messages {
			body, err := base64.StdEncoding.DecodeString(m.Body)
			if err != nil || len(body) > 128_000 {
				http.Error(w, "bad message", http.StatusBadRequest)
				return
			}
			ct := m.ContentType
			if ct == "" {
				ct = "v8"
			}
			d := delay
			if m.DelaySecs != nil {
				d = *m.DelaySecs
			}
			if err := b.Store.Enqueue(k, Msg{ID: newID(), Timestamp: now.UnixMilli(), ContentType: ct, Body: body}, now.Add(time.Duration(d)*time.Second)); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			meter.Add(r, "queue.messages", 1)
		}
	default:
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	n, _ := b.Store.Size(k)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"metadata": map[string]any{"metrics": map[string]any{"backlogCount": n, "backlogBytes": 0, "oldestMessageTimestamp": 0}}})
}
