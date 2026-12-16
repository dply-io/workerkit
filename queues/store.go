// Package queues implements Workers Queues: the producer protocol workerd's queue binding
// speaks (POST /message, /batch), a store with delays, leases and retries (memory or
// Valkey), and a broker that delivers batches to the consumer worker's queue() handler,
// with retries and a dead-letter queue.
package queues

import (
	"sort"
	"sync"
	"time"
)

// Key names one queue of one tenant.
type Key struct{ Tenant, Queue string }

// Msg is a queued message. Body is raw bytes; ContentType is text, json, bytes or v8.
type Msg struct {
	ID          string
	Timestamp   int64 // ms
	ContentType string
	Body        []byte
	Attempts    int // deliveries so far (set by Claim)
}

// Store keeps messages. A claimed message is leased: it stays in the store and comes back
// by itself if it is neither acked nor retried before the lease ends (at-least-once).
type Store interface {
	Enqueue(k Key, m Msg, due time.Time) error
	// Pending returns how many messages are due at now and the due time of the oldest.
	Pending(k Key, now time.Time) (n int, oldest time.Time, err error)
	// Claim leases up to n due messages (oldest first) and counts a delivery attempt on each.
	Claim(k Key, n int, now, leaseUntil time.Time) ([]Msg, error)
	Ack(k Key, id string) error
	// Retry makes a claimed message due again at the given time.
	Retry(k Key, id string, due time.Time) error
	// Size is the number of stored messages (due, delayed and in flight).
	Size(k Key) (int, error)
	// Peek lists up to n stored messages, soonest due first, without claiming them (for a dashboard).
	Peek(k Key, n int) ([]Peeked, error)
}

type memMsg struct {
	Msg
	due time.Time
}

// Memory is a Store in process memory (tests, local runs).
type Memory struct {
	mu sync.Mutex
	q  map[Key][]*memMsg
}

func NewMemory() *Memory { return &Memory{q: map[Key][]*memMsg{}} }

func (s *Memory) Enqueue(k Key, m Msg, due time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.q[k] = append(s.q[k], &memMsg{m, due})
	return nil
}

func (s *Memory) dueList(k Key, now time.Time) []*memMsg {
	var out []*memMsg
	for _, m := range s.q[k] {
		if !m.due.After(now) {
			out = append(out, m)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].due.Before(out[j].due) })
	return out
}

func (s *Memory) Pending(k Key, now time.Time) (int, time.Time, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.dueList(k, now)
	if len(d) == 0 {
		return 0, time.Time{}, nil
	}
	return len(d), d[0].due, nil
}

func (s *Memory) Claim(k Key, n int, now, lease time.Time) ([]Msg, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.dueList(k, now)
	if len(d) > n {
		d = d[:n]
	}
	out := make([]Msg, len(d))
	for i, m := range d {
		m.Attempts++
		m.due = lease
		out[i] = m.Msg
	}
	return out, nil
}

func (s *Memory) Ack(k Key, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	l := s.q[k]
	for i, m := range l {
		if m.ID == id {
			s.q[k] = append(l[:i], l[i+1:]...)
			break
		}
	}
	return nil
}

func (s *Memory) Retry(k Key, id string, due time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, m := range s.q[k] {
		if m.ID == id {
			m.due = due
		}
	}
	return nil
}

func (s *Memory) Size(k Key) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.q[k]), nil
}

// Peeked is a stored message as it sits, without claiming it: Due is when it is next
// delivered (a lease end while in flight, a later time when delayed or retrying).
type Peeked struct {
	Msg
	Due time.Time
}

// Peek lists up to n stored messages, soonest due first, without claiming them.
func (s *Memory) Peek(k Key, n int) ([]Peeked, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l := append([]*memMsg(nil), s.q[k]...)
	sort.SliceStable(l, func(i, j int) bool { return l[i].due.Before(l[j].due) })
	if len(l) > n {
		l = l[:n]
	}
	out := make([]Peeked, len(l))
	for i, m := range l {
		out[i] = Peeked{m.Msg, m.due}
	}
	return out, nil
}
