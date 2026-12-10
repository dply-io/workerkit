// Package workflows implements Workers Workflows: durable, replayable multi-step
// functions. Instance state (step results, sleeps, retries, events) lives in a Store; the
// worker's own code runs the steps (see workerd.WrapperJS) and the Engine here re-drives
// an instance whenever it is due, waking the worker if it sleeps.
package workflows

import (
	"encoding/json"
	"errors"
	"strconv"
	"sync"
	"time"

	"github.com/dply-io/workerkit/internal/resp"
)

// Instance is one workflow run.
type Instance struct {
	Tenant   string `json:"tenant"`
	Worker   string `json:"worker"`   // deploy name of the worker that hosts the class
	Workflow string `json:"workflow"` // the workflow's name in wrangler.toml
	Class    string `json:"class"`
	ID       string `json:"id"`

	Status  string          `json:"status"` // queued, running, waiting, paused, complete, errored, terminated
	Params  json.RawMessage `json:"params,omitempty"`
	Created int64           `json:"created"` // ms
	Output  json.RawMessage `json:"output,omitempty"`
	Error   *ErrInfo        `json:"error,omitempty"`

	Steps  map[string]*Step `json:"steps"`
	Events []Event          `json:"events,omitempty"` // sent, not yet consumed by waitForEvent

	WakeAt   int64 `json:"wakeAt"` // ms the engine should (re)run the instance; 0 = nothing scheduled
	Failures int   `json:"failures"`
}

// Step is the durable state of one named step.
type Step struct {
	Status   string          `json:"status"` // done, failed, retrying, sleeping, waiting
	Result   json.RawMessage `json:"result,omitempty"`
	Error    *ErrInfo        `json:"error,omitempty"`
	Attempts int             `json:"attempts,omitempty"`
	Until    int64           `json:"until,omitempty"` // retryAt / sleep end / event timeout, ms
}

// ErrInfo is a serialized error.
type ErrInfo struct {
	Name    string `json:"name"`
	Message string `json:"message"`
}

// Event is a payload sent to an instance with sendEvent.
type Event struct {
	Type      string          `json:"type"`
	Payload   json.RawMessage `json:"payload"`
	Timestamp int64           `json:"timestamp"`
}

// Key identifies an instance in a Store.
func Key(tenant, workflow, id string) string { return tenant + "/" + workflow + "/" + id }

// Store keeps instances and a schedule of when each is due.
type Store interface {
	Get(key string) (*Instance, error) // nil, nil when missing
	// Put writes the instance and schedules it at in.WakeAt (unscheduled when 0).
	Put(key string, in *Instance) error
	// Due returns up to n keys scheduled at or before now.
	Due(now time.Time, n int) ([]string, error)
}

var ErrExists = errors.New("instance.already_exists")

// Memory is a Store in process memory.
type Memory struct {
	mu sync.Mutex
	m  map[string][]byte
}

func NewMemory() *Memory { return &Memory{m: map[string][]byte{}} }

func (s *Memory) Get(key string) (*Instance, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.m[key]
	if !ok {
		return nil, nil
	}
	var in Instance
	return &in, json.Unmarshal(b, &in)
}

func (s *Memory) Put(key string, in *Instance) error {
	b, err := json.Marshal(in)
	s.mu.Lock()
	s.m[key] = b
	s.mu.Unlock()
	return err
}

func (s *Memory) Due(now time.Time, n int) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var keys []string
	for k, b := range s.m {
		var in struct {
			WakeAt int64 `json:"wakeAt"`
		}
		json.Unmarshal(b, &in)
		if in.WakeAt > 0 && in.WakeAt <= now.UnixMilli() {
			if keys = append(keys, k); len(keys) >= n {
				break
			}
		}
	}
	return keys, nil
}

// Valkey stores each instance as a JSON string "wf:i:<key>" and the schedule in the sorted
// set "wf:due" (member = key, score = wakeAt).
type Valkey struct{ c *resp.Conn }

func NewValkey(addr, password string) *Valkey { return &Valkey{c: resp.New(addr, password)} }

func (s *Valkey) Get(key string) (*Instance, error) {
	out, err := s.c.Do([]string{"GET", "wf:i:" + key})
	if err != nil || out[0] == nil {
		return nil, err
	}
	var in Instance
	return &in, json.Unmarshal(out[0].([]byte), &in)
}

func (s *Valkey) Put(key string, in *Instance) error {
	b, _ := json.Marshal(in)
	cmds := [][]string{{"SET", "wf:i:" + key, string(b)}}
	if in.WakeAt > 0 {
		cmds = append(cmds, []string{"ZADD", "wf:due", strconv.FormatInt(in.WakeAt, 10), key})
	} else {
		cmds = append(cmds, []string{"ZREM", "wf:due", key})
	}
	_, err := s.c.Do(cmds...)
	return err
}

func (s *Valkey) Due(now time.Time, n int) ([]string, error) {
	out, err := s.c.Do([]string{"ZRANGEBYSCORE", "wf:due", "-inf", strconv.FormatInt(now.UnixMilli(), 10), "LIMIT", "0", strconv.Itoa(n)})
	if err != nil {
		return nil, err
	}
	var keys []string
	for _, k := range out[0].([]any) {
		keys = append(keys, string(k.([]byte)))
	}
	return keys, nil
}
