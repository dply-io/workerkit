// Package kv implements Workers KV: the HTTP protocol workerd's kvNamespace binding
// speaks, over a Store (memory, Valkey).
package kv

import (
	"encoding/json"
	"sort"
	"strings"
	"sync"
	"time"
)

// Entry is one stored value.
type Entry struct {
	Value      []byte
	Metadata   json.RawMessage // JSON or empty
	Expiration int64           // unix seconds, 0 = never
}

// Key is one list() result.
type Key struct {
	Name       string
	Expiration int64
	Metadata   json.RawMessage
}

// Store is a namespace-scoped KV backend. ns is "<tenant>/<namespace id>".
type Store interface {
	Get(ns, key string) (*Entry, error) // nil, nil when missing or expired
	Put(ns, key string, e Entry) error
	Delete(ns, key string) error
	// List returns keys sorted by name, starting after cursor (a key name), and the next
	// cursor ("" when done).
	List(ns, prefix, cursor string, limit int) (keys []Key, next string, err error)
}

// Memory is a Store in process memory (tests, local runs).
type Memory struct {
	mu sync.Mutex
	m  map[string]map[string]Entry
}

func NewMemory() *Memory { return &Memory{m: map[string]map[string]Entry{}} }

func (s *Memory) Get(ns, key string) (*Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.m[ns][key]
	if !ok || (e.Expiration != 0 && e.Expiration <= time.Now().Unix()) {
		return nil, nil
	}
	return &e, nil
}

func (s *Memory) Put(ns, key string, e Entry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.m[ns] == nil {
		s.m[ns] = map[string]Entry{}
	}
	s.m[ns][key] = e
	return nil
}

func (s *Memory) Delete(ns, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.m[ns], key)
	return nil
}

func (s *Memory) List(ns, prefix, cursor string, limit int) ([]Key, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var names []string
	now := time.Now().Unix()
	for k, e := range s.m[ns] {
		if strings.HasPrefix(k, prefix) && k > cursor && (e.Expiration == 0 || e.Expiration > now) {
			names = append(names, k)
		}
	}
	sort.Strings(names)
	next := ""
	if len(names) > limit {
		names = names[:limit]
		next = names[limit-1]
	}
	keys := make([]Key, len(names))
	for i, n := range names {
		e := s.m[ns][n]
		keys[i] = Key{n, e.Expiration, e.Metadata}
	}
	return keys, next, nil
}
