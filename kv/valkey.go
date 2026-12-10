package kv

import (
	"encoding/json"
	"github.com/dply-io/workerkit/internal/resp"
	"strconv"
)

// Valkey stores KV in Valkey (or Redis). Per entry one hash "kv:<ns>:v:<key>" with fields
// v (value), m (metadata JSON), e (expiration), expiring natively with EXPIREAT; per
// namespace one sorted set "kv:<ns>:i" (all scores 0) read with ZRANGEBYLEX, which gives
// list() its sorted, prefix and cursor semantics. Expired keys leave the index lazily.
type Valkey struct{ c *resp.Conn }

func NewValkey(addr, password string) *Valkey {
	return &Valkey{c: resp.New(addr, password)}
}

func vkey(ns, key string) string { return "kv:" + ns + ":v:" + key }
func ikey(ns string) string      { return "kv:" + ns + ":i" }

func (s *Valkey) Put(ns, key string, e Entry) error {
	cmds := [][]string{
		{"MULTI"},
		{"DEL", vkey(ns, key)},
		{"HSET", vkey(ns, key), "v", string(e.Value), "m", string(e.Metadata), "e", strconv.FormatInt(e.Expiration, 10)},
	}
	if e.Expiration != 0 {
		cmds = append(cmds, []string{"EXPIREAT", vkey(ns, key), strconv.FormatInt(e.Expiration, 10)})
	}
	cmds = append(cmds, []string{"ZADD", ikey(ns), "0", key}, []string{"EXEC"})
	_, err := s.c.Do(cmds...)
	return err
}

func (s *Valkey) Get(ns, key string) (*Entry, error) {
	out, err := s.c.Do([]string{"HMGET", vkey(ns, key), "v", "m", "e"})
	if err != nil {
		return nil, err
	}
	return entryFrom(out[0].([]any)), nil
}

func entryFrom(f []any) *Entry {
	v, ok := f[0].([]byte)
	if !ok {
		return nil
	}
	e := &Entry{Value: v}
	if m, _ := f[1].([]byte); len(m) > 0 {
		e.Metadata = json.RawMessage(m)
	}
	if x, _ := f[2].([]byte); len(x) > 0 {
		e.Expiration, _ = strconv.ParseInt(string(x), 10, 64)
	}
	return e
}

func (s *Valkey) Delete(ns, key string) error {
	_, err := s.c.Do([]string{"MULTI"}, []string{"DEL", vkey(ns, key)}, []string{"ZREM", ikey(ns), key}, []string{"EXEC"})
	return err
}

func (s *Valkey) List(ns, prefix, cursor string, limit int) ([]Key, string, error) {
	lo, hi := "-", "+"
	if prefix != "" {
		lo, hi = "["+prefix, "["+prefix+"\xff"
	}
	if cursor != "" {
		lo = "(" + cursor
	}
	out, err := s.c.Do([]string{"ZRANGEBYLEX", ikey(ns), lo, hi, "LIMIT", "0", strconv.Itoa(limit + 1)})
	if err != nil {
		return nil, "", err
	}
	var names []string
	for _, n := range out[0].([]any) {
		names = append(names, string(n.([]byte)))
	}
	more := len(names) > limit
	if more {
		names = names[:limit]
	}
	cmds := make([][]string, len(names))
	for i, n := range names {
		cmds[i] = []string{"HMGET", vkey(ns, n), "m", "e"}
	}
	var keys []Key
	if len(cmds) > 0 {
		res, err := s.c.Do(cmds...)
		if err != nil {
			return nil, "", err
		}
		for i, r := range res {
			f := r.([]any)
			x, _ := f[1].([]byte)
			if f[0] == nil && f[1] == nil { // hash expired: prune the index
				s.c.Do([]string{"ZREM", ikey(ns), names[i]})
				continue
			}
			k := Key{Name: names[i]}
			if m, _ := f[0].([]byte); len(m) > 0 {
				k.Metadata = json.RawMessage(m)
			}
			k.Expiration, _ = strconv.ParseInt(string(x), 10, 64)
			keys = append(keys, k)
		}
	}
	next := ""
	if more && len(names) > 0 {
		next = names[len(names)-1]
	}
	return keys, next, nil
}
