package workflows

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Runner runs one drive of an instance inside the worker that hosts its class, waking the
// worker if needed, and returns when the run suspended or finished.
type Runner interface {
	RunWorkflow(in Instance) error
}

// Engine owns the schedule and the HTTP surface (binding calls and the runner's calls).
type Engine struct {
	Store   Store
	Runner  Runner
	Resolve func(token string) (tenant string, ok bool)
	Lease   time.Duration // a run that has not reported back after this long is run again; default 15 min

	mu      sync.Mutex // serializes read-modify-write of instances (one engine replica)
	running map[string]bool
	kick    chan struct{}
}

func New(store Store, r Runner, resolve func(string) (string, bool)) *Engine {
	e := &Engine{Store: store, Runner: r, Resolve: resolve, Lease: 15 * time.Minute, running: map[string]bool{}, kick: make(chan struct{}, 1)}
	go e.loop()
	return e
}

func (e *Engine) loop() {
	t := time.NewTicker(250 * time.Millisecond)
	for {
		select {
		case <-t.C:
		case <-e.kick:
		}
		e.tick(time.Now())
	}
}

// tick starts a run for every due instance that is not already running here.
func (e *Engine) tick(now time.Time) {
	keys, err := e.Store.Due(now, 50)
	if err != nil {
		log.Printf("workflows: %v", err)
		return
	}
	for _, k := range keys {
		e.mu.Lock()
		if e.running[k] {
			e.mu.Unlock()
			continue
		}
		in, err := e.Store.Get(k)
		if err != nil || in == nil || in.WakeAt == 0 || in.WakeAt > now.UnixMilli() || in.Status == "paused" || in.Status == "terminated" || in.Status == "complete" || in.Status == "errored" {
			if in != nil && in.WakeAt != 0 && (in.Status == "paused" || in.Status == "terminated" || in.Status == "complete" || in.Status == "errored") {
				in.WakeAt = 0
				e.Store.Put(k, in)
			}
			e.mu.Unlock()
			continue
		}
		in.Status = "running"
		in.WakeAt = now.Add(e.Lease).UnixMilli() // if the run never reports back, it is driven again
		e.Store.Put(k, in)
		e.running[k] = true
		e.mu.Unlock()
		go e.run(k, *in)
	}
}

func (e *Engine) run(k string, in Instance) {
	err := e.Runner.RunWorkflow(in)
	e.mu.Lock()
	defer e.mu.Unlock()
	delete(e.running, k)
	cur, gerr := e.Store.Get(k)
	if gerr != nil || cur == nil {
		return
	}
	if err != nil { // the worker could not run it (crashed, gone): try again soon, give up after 5
		cur.Failures++
		log.Printf("workflow %s: run failed (%d): %v", k, cur.Failures, err)
		if cur.Failures >= 5 {
			cur.Status, cur.WakeAt = "errored", 0
			cur.Error = &ErrInfo{"Error", "the worker failed to run this workflow: " + err.Error()}
		} else if cur.Status == "running" {
			cur.WakeAt = time.Now().Add(5 * time.Second).UnixMilli()
		}
		e.Store.Put(k, cur)
		return
	}
	if cur.Failures != 0 {
		cur.Failures = 0
		e.Store.Put(k, cur)
	}
}

func (e *Engine) poke() {
	select {
	case e.kick <- struct{}{}:
	default:
	}
}

// view is what status() returns.
func view(in *Instance) map[string]any {
	st := in.Status
	if st == "queued" || st == "running" || st == "waiting" || st == "paused" || st == "terminated" || st == "complete" || st == "errored" {
	} else {
		st = "unknown"
	}
	v := map[string]any{"status": st}
	if in.Error != nil {
		v["error"] = map[string]string{"name": in.Error.Name, "message": in.Error.Message}
	}
	if in.Output != nil {
		v["output"] = in.Output
	}
	return v
}

func newID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

// ServeHTTP handles two families of calls. From the binding stub (headers X-Workflow, X-Class
// and X-Worker-Name are injected by workerd): POST /create, /createBatch, /get, /pause,
// /resume, /terminate, /restart, /sendEvent. From the runner inside the worker: POST
// /run/load, /run/step, /run/suspend, /run/finish.
func (e *Engine) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	tenant, ok := e.Resolve(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	if !ok || r.Method != "POST" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	var body struct {
		ID       string          `json:"id"`
		Workflow string          `json:"workflow"`
		Params   json.RawMessage `json:"params"`
		Batch    []struct {
			ID     string          `json:"id"`
			Params json.RawMessage `json:"params"`
		} `json:"batch"`
		Name    string          `json:"name"`
		Step    *Step           `json:"step"`
		Until   int64           `json:"until"`
		Output  json.RawMessage `json:"output"`
		Error   *ErrInfo        `json:"error"`
		Event   *Event          `json:"event"`
		Consume string          `json:"consume"`
	}
	b, _ := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	if len(b) > 0 && json.Unmarshal(b, &body) != nil {
		reply(w, 400, map[string]string{"error": "bad request"})
		return
	}
	workflow, class, worker := r.Header.Get("X-Workflow"), r.Header.Get("X-Class"), r.Header.Get("X-Worker-Name")
	if strings.HasPrefix(r.URL.Path, "/run/") {
		workflow = body.Workflow
	}
	if workflow == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	create := func(id string, params json.RawMessage) (*Instance, error) {
		if id == "" {
			id = newID()
		}
		if len(id) > 100 || strings.ContainsAny(id, "/\x00") {
			return nil, errors.New("instance id must be up to 100 characters without /")
		}
		if len(params) > 1<<20 {
			return nil, errors.New("params are limited to 1 MiB")
		}
		k := Key(tenant, workflow, id)
		if old, _ := e.Store.Get(k); old != nil {
			return nil, ErrExists
		}
		now := time.Now().UnixMilli()
		in := &Instance{Tenant: tenant, Worker: worker, Workflow: workflow, Class: class, ID: id, Status: "queued", Params: params, Created: now, Steps: map[string]*Step{}, WakeAt: now}
		return in, e.Store.Put(k, in)
	}
	key := Key(tenant, workflow, body.ID)
	load := func() *Instance {
		in, _ := e.Store.Get(key)
		return in
	}
	switch r.URL.Path {
	case "/create":
		in, err := create(body.ID, body.Params)
		if err != nil {
			reply(w, 409, map[string]string{"error": err.Error()})
			return
		}
		e.poke()
		reply(w, 200, map[string]string{"id": in.ID})
	case "/createBatch":
		ids := []string{}
		for _, it := range body.Batch {
			in, err := create(it.ID, it.Params)
			if err != nil {
				reply(w, 409, map[string]string{"error": err.Error()})
				return
			}
			ids = append(ids, in.ID)
		}
		e.poke()
		reply(w, 200, map[string]any{"ids": ids})
	case "/get":
		in := load()
		if in == nil {
			reply(w, 404, map[string]string{"error": "instance.not_found"})
			return
		}
		reply(w, 200, view(in))
	case "/pause", "/resume", "/terminate", "/restart":
		in := load()
		if in == nil {
			reply(w, 404, map[string]string{"error": "instance.not_found"})
			return
		}
		finished := in.Status == "complete" || in.Status == "errored" || in.Status == "terminated"
		switch r.URL.Path {
		case "/pause":
			if !finished {
				in.Status, in.WakeAt = "paused", 0
			}
		case "/resume":
			if in.Status == "paused" {
				in.Status, in.WakeAt = "queued", time.Now().UnixMilli()
			}
		case "/terminate":
			if !finished {
				in.Status, in.WakeAt = "terminated", 0
			}
		case "/restart":
			in.Status, in.Steps, in.Events, in.Output, in.Error, in.Failures = "queued", map[string]*Step{}, nil, nil, nil, 0
			in.WakeAt = time.Now().UnixMilli()
		}
		e.Store.Put(key, in)
		e.poke()
		reply(w, 200, view(in))
	case "/sendEvent":
		in := load()
		if in == nil || body.Event == nil || body.Event.Type == "" {
			reply(w, 404, map[string]string{"error": "instance.not_found"})
			return
		}
		body.Event.Timestamp = time.Now().UnixMilli()
		in.Events = append(in.Events, *body.Event)
		if in.Status == "waiting" {
			in.WakeAt = time.Now().UnixMilli()
		}
		e.Store.Put(key, in)
		e.poke()
		reply(w, 200, map[string]bool{"ok": true})
	case "/run/load":
		in := load()
		if in == nil {
			reply(w, 404, map[string]string{"error": "instance.not_found"})
			return
		}
		reply(w, 200, in)
	case "/run/step": // persist one step's state; the answer tells the runner to stop if the instance was paused or terminated
		in := load()
		if in == nil || body.Step == nil || body.Name == "" {
			reply(w, 404, map[string]string{"error": "instance.not_found"})
			return
		}
		if len(body.Step.Result) > 1<<20 {
			body.Step.Status, body.Step.Result = "failed", nil
			body.Step.Error = &ErrInfo{"Error", "step results are limited to 1 MiB"}
		}
		in.Steps[body.Name] = body.Step
		if body.Consume != "" { // a waitForEvent step took the first queued event of this type
			for i, ev := range in.Events {
				if ev.Type == body.Consume {
					in.Events = append(in.Events[:i], in.Events[i+1:]...)
					break
				}
			}
		}
		e.Store.Put(key, in)
		reply(w, 200, map[string]string{"status": in.Status})
	case "/run/suspend": // the run stopped to wait: sleeping, retrying or waiting for an event
		in := load()
		if in == nil {
			reply(w, 404, map[string]string{"error": "instance.not_found"})
			return
		}
		if in.Status == "running" {
			in.Status = "waiting"
			in.WakeAt = body.Until
			if len(in.Events) > 0 && body.Name == "event" { // an event arrived while the run was suspending
				in.WakeAt = time.Now().UnixMilli()
			}
			e.Store.Put(key, in)
		}
		reply(w, 200, map[string]string{"status": in.Status})
	case "/run/finish":
		in := load()
		if in == nil {
			reply(w, 404, map[string]string{"error": "instance.not_found"})
			return
		}
		if in.Status == "running" || in.Status == "waiting" {
			if body.Error != nil {
				in.Status, in.Error = "errored", body.Error
			} else {
				in.Status, in.Output = "complete", body.Output
			}
			in.WakeAt = 0
			e.Store.Put(key, in)
		}
		reply(w, 200, map[string]string{"status": in.Status})
	default:
		http.Error(w, "not found", http.StatusNotFound)
	}
}
