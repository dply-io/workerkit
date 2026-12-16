package queues

import (
	"strconv"
	"time"

	"github.com/dply-io/workerkit/internal/resp"
)

// Valkey stores a queue as a sorted set of message ids scored by due time (a lease moves
// the score into the future), plus one hash per message. A sorted set rather than a
// stream because delays, per-message retry and lease expiry are one ZADD each.
type Valkey struct{ c *resp.Conn }

func NewValkey(addr, password string) *Valkey { return &Valkey{c: resp.New(addr, password)} }

func zkey(k Key) string            { return "q:" + k.Tenant + "/" + k.Queue + ":z" }
func mkey(k Key, id string) string { return "q:" + k.Tenant + "/" + k.Queue + ":m:" + id }

func ms(t time.Time) string { return strconv.FormatInt(t.UnixMilli(), 10) }

func (s *Valkey) Enqueue(k Key, m Msg, due time.Time) error {
	_, err := s.c.Do([]string{"MULTI"},
		[]string{"HSET", mkey(k, m.ID), "ct", m.ContentType, "ts", strconv.FormatInt(m.Timestamp, 10), "att", "0", "body", string(m.Body)},
		[]string{"EXPIRE", mkey(k, m.ID), strconv.Itoa(4 * 24 * 3600)}, // Cloudflare's default retention
		[]string{"ZADD", zkey(k), ms(due), m.ID},
		[]string{"EXEC"})
	return err
}

func (s *Valkey) Pending(k Key, now time.Time) (int, time.Time, error) {
	out, err := s.c.Do([]string{"ZCOUNT", zkey(k), "-inf", ms(now)}, []string{"ZRANGEBYSCORE", zkey(k), "-inf", ms(now), "WITHSCORES", "LIMIT", "0", "1"})
	if err != nil {
		return 0, time.Time{}, err
	}
	n := int(out[0].(int64))
	var oldest time.Time
	if a := out[1].([]any); len(a) == 2 {
		f, _ := strconv.ParseFloat(string(a[1].([]byte)), 64)
		oldest = time.UnixMilli(int64(f))
	}
	return n, oldest, nil
}

const claimLua = `
local ids = redis.call('ZRANGEBYSCORE', KEYS[1], '-inf', ARGV[1], 'LIMIT', 0, ARGV[2])
for _, id in ipairs(ids) do redis.call('ZADD', KEYS[1], ARGV[3], id) end
return ids`

func (s *Valkey) Claim(k Key, n int, now, lease time.Time) ([]Msg, error) {
	out, err := s.c.Do([]string{"EVAL", claimLua, "1", zkey(k), ms(now), strconv.Itoa(n), ms(lease)})
	if err != nil {
		return nil, err
	}
	ids := out[0].([]any)
	var cmds [][]string
	for _, id := range ids {
		key := mkey(k, string(id.([]byte)))
		cmds = append(cmds, []string{"HINCRBY", key, "att", "1"}, []string{"HMGET", key, "ct", "ts", "body"})
	}
	if len(cmds) == 0 {
		return nil, nil
	}
	res, err := s.c.Do(cmds...)
	if err != nil {
		return nil, err
	}
	var msgs []Msg
	for i, id := range ids {
		f := res[2*i+1].([]any)
		if f[0] == nil { // hash expired: drop the id
			s.c.Do([]string{"ZREM", zkey(k), string(id.([]byte))})
			continue
		}
		ts, _ := strconv.ParseInt(string(f[1].([]byte)), 10, 64)
		msgs = append(msgs, Msg{ID: string(id.([]byte)), ContentType: string(f[0].([]byte)), Timestamp: ts, Body: f[2].([]byte), Attempts: int(res[2*i].(int64))})
	}
	return msgs, nil
}

func (s *Valkey) Ack(k Key, id string) error {
	_, err := s.c.Do([]string{"ZREM", zkey(k), id}, []string{"DEL", mkey(k, id)})
	return err
}

func (s *Valkey) Retry(k Key, id string, due time.Time) error {
	_, err := s.c.Do([]string{"ZADD", zkey(k), "XX", ms(due), id})
	return err
}

func (s *Valkey) Size(k Key) (int, error) {
	out, err := s.c.Do([]string{"ZCARD", zkey(k)})
	if err != nil {
		return 0, err
	}
	return int(out[0].(int64)), nil
}

// Peek lists up to n stored messages, soonest due first, without claiming them.
func (s *Valkey) Peek(k Key, n int) ([]Peeked, error) {
	out, err := s.c.Do([]string{"ZRANGE", zkey(k), "0", strconv.Itoa(n - 1), "WITHSCORES"})
	if err != nil {
		return nil, err
	}
	a := out[0].([]any)
	var cmds [][]string
	for i := 0; i+1 < len(a); i += 2 {
		cmds = append(cmds, []string{"HMGET", mkey(k, string(a[i].([]byte))), "ct", "ts", "att", "body"})
	}
	if len(cmds) == 0 {
		return nil, nil
	}
	res, err := s.c.Do(cmds...)
	if err != nil {
		return nil, err
	}
	var msgs []Peeked
	for i, r := range res {
		f := r.([]any)
		if f[0] == nil { // expired hash; Claim drops the id
			continue
		}
		due, _ := strconv.ParseFloat(string(a[2*i+1].([]byte)), 64)
		ts, _ := strconv.ParseInt(string(f[1].([]byte)), 10, 64)
		att, _ := strconv.Atoi(string(f[2].([]byte)))
		msgs = append(msgs, Peeked{Msg{ID: string(a[2*i].([]byte)), ContentType: string(f[0].([]byte)), Timestamp: ts, Attempts: att, Body: f[3].([]byte)}, time.UnixMilli(int64(due))})
	}
	return msgs, nil
}
