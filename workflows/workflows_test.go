package workflows

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

var runID = strconv.FormatInt(time.Now().UnixNano(), 36)

type fake struct {
	runs chan Instance
}

func (f *fake) RunWorkflow(in Instance) error { f.runs <- in; return nil }

func engine(s Store) (*Engine, *fake) {
	f := &fake{runs: make(chan Instance, 16)}
	e := &Engine{Store: s, Runner: f, Resolve: func(t string) (string, bool) { return "t-" + runID + t, t != "" }, Lease: time.Minute, running: map[string]bool{}, kick: make(chan struct{}, 1)}
	return e, f
}

func call(t *testing.T, e *Engine, tok, path string, hdr map[string]string, body string) (int, map[string]any) {
	t.Helper()
	r := httptest.NewRequest("POST", path, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+tok)
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	e.ServeHTTP(w, r)
	var out map[string]any
	json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func suite(t *testing.T, s Store) {
	e, f := engine(s)
	wf := "wf" + strconv.FormatInt(time.Now().UnixNano(), 36)
	bind := map[string]string{"X-Workflow": wf, "X-Class": "Flow", "X-Worker-Name": "w"}
	run := map[string]string{}
	runCall := func(tok, path, id, extra string) map[string]any {
		_, out := call(t, e, tok, path, run, `{"workflow":"`+wf+`","id":"`+id+`"`+extra+`}`)
		return out
	}
	status := func(tok, id string) string {
		_, out := call(t, e, tok, "/get", bind, `{"id":"`+id+`"}`)
		s, _ := out["status"].(string)
		return s
	}
	drive := func() Instance { // what the engine's loop does, driven by hand
		e.tick(time.Now())
		for { // a shared Valkey may hold due instances of earlier runs: skip them
			select {
			case in := <-f.runs:
				if in.Workflow == wf {
					return in
				}
			case <-time.After(time.Second):
				t.Fatal("instance was not run")
				return Instance{}
			}
		}
	}

	if c, out := call(t, e, "a", "/create", bind, `{"id":"i1","params":{"n":1}}`); c != 200 || out["id"] != "i1" {
		t.Fatalf("create: %d %v", c, out)
	}
	if c, _ := call(t, e, "a", "/create", bind, `{"id":"i1"}`); c != 409 {
		t.Fatalf("duplicate id: %d", c)
	}
	if status("b", "i1") != "" { // another tenant has no such instance
		t.Fatal("cross-tenant read")
	}
	in := drive()
	if in.ID != "i1" || in.Worker != "w" || in.Class != "Flow" || string(in.Params) != `{"n":1}` || in.Status != "running" {
		t.Fatalf("run: %+v", in)
	}
	// the runner saves a step, then suspends until a time in the past: the engine drives it again
	runCall("a", "/run/step", "i1", `,"name":"s1","step":{"status":"done","result":42}`)
	runCall("a", "/run/suspend", "i1", `,"until":`+strconv.FormatInt(time.Now().Add(-time.Second).UnixMilli(), 10))
	if status("a", "i1") != "waiting" {
		t.Fatalf("status %s", status("a", "i1"))
	}
	in = drive()
	if in.Steps["s1"] == nil || string(in.Steps["s1"].Result) != "42" {
		t.Fatalf("replay lost the step: %+v", in.Steps)
	}
	// suspended into the future: not due
	runCall("a", "/run/suspend", "i1", `,"until":`+strconv.FormatInt(time.Now().Add(time.Hour).UnixMilli(), 10))
	e.tick(time.Now())
	select {
	case <-f.runs:
		t.Fatal("ran before it was due")
	case <-time.After(50 * time.Millisecond):
	}
	// an event wakes a waiting instance at once and is consumed by the step that takes it
	call(t, e, "a", "/sendEvent", bind, `{"id":"i1","event":{"type":"approval","payload":{"ok":true}}}`)
	in = drive()
	if len(in.Events) != 1 || in.Events[0].Type != "approval" {
		t.Fatalf("event not delivered: %+v", in.Events)
	}
	runCall("a", "/run/step", "i1", `,"name":"w","step":{"status":"done","result":1},"consume":"approval"`)
	// pause stops scheduling, resume restarts it, terminate stops for good and tells the runner
	call(t, e, "a", "/pause", bind, `{"id":"i1"}`)
	if status("a", "i1") != "paused" {
		t.Fatal("pause")
	}
	if out := runCall("a", "/run/step", "i1", `,"name":"s2","step":{"status":"done","result":1}`); out["status"] != "paused" {
		t.Fatalf("runner not told about the pause: %v", out)
	}
	call(t, e, "a", "/resume", bind, `{"id":"i1"}`)
	in = drive()
	if len(in.Events) != 0 {
		t.Fatalf("consumed event still queued: %+v", in.Events)
	}
	call(t, e, "a", "/terminate", bind, `{"id":"i1"}`)
	if out := runCall("a", "/run/step", "i1", `,"name":"s3","step":{"status":"done","result":1}`); out["status"] != "terminated" {
		t.Fatalf("runner not told about the termination: %v", out)
	}
	// finishing stores the output; a finished instance is not run again
	call(t, e, "a", "/create", bind, `{"id":"i2"}`)
	drive()
	runCall("a", "/run/finish", "i2", `,"output":{"done":true}`)
	_, out := call(t, e, "a", "/get", bind, `{"id":"i2"}`)
	if out["status"] != "complete" || out["output"] == nil {
		t.Fatalf("finish: %v", out)
	}
	e.tick(time.Now())
	select {
	case <-f.runs:
		t.Fatal("a finished instance ran again")
	case <-time.After(50 * time.Millisecond):
	}
	// restart clears the steps and runs from the top
	call(t, e, "a", "/restart", bind, `{"id":"i2"}`)
	in = drive()
	if len(in.Steps) != 0 {
		t.Fatalf("restart kept steps: %+v", in.Steps)
	}
	call(t, e, "a", "/terminate", bind, `{"id":"i2"}`) // leave nothing scheduled in a shared Valkey
	if c, _ := call(t, e, "", "/create", bind, `{}`); c != 401 {
		t.Fatalf("no token: %d", c)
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
