package actors

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/websocket"
)

func TestHTTP(t *testing.T) {
	var gotPath, gotAuth, gotWorker, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotAuth, gotWorker = r.URL.EscapedPath(), r.Header.Get("Authorization"), r.Header.Get("X-Worker")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		switch {
		case r.URL.Path == "/actors/chat/[\"gone\"]/action/say":
			w.WriteHeader(404)
			io.WriteString(w, `{"ok":false,"error":{"code":"actor_not_found","message":"actor not found"}}`)
		case r.URL.Path == "/actors/chat/[\"x\"]/action/html":
			io.WriteString(w, "<html>") // a proxy page, not the actor protocol
		default:
			io.WriteString(w, `{"ok":true,"value":{"id":7,"who":"ann"}}`)
		}
	}))
	defer srv.Close()
	c := New(srv.URL+"/", WithToken("tok"), WithHeader("X-Worker", "actors-chat"))
	ctx := context.Background()

	tests := []struct {
		name     string
		do       func() (any, error)
		path     string
		body     string
		wantCode string
		wantID   int
	}{
		{"action", func() (any, error) {
			var v struct{ ID int }
			return &v, c.Actor("chat").GetOrCreate("room 1").Call(ctx, &v, "say", "ann", "hi")
		}, `/actors/chat/%5B%22room%201%22%5D/action/say`, `{"args":["ann","hi"],"create":true}`, "", 7},
		{"no args, input", func() (any, error) {
			return nil, c.Actor("chat").GetOrCreate().WithInput(map[string]int{"n": 1}).Call(ctx, nil, "history")
		}, `/actors/chat/%5B%5D/action/history`, `{"args":[],"create":true,"input":{"n":1}}`, "", 0},
		{"get never creates", func() (any, error) {
			return nil, c.Actor("chat").Get("gone").Call(ctx, nil, "say")
		}, `/actors/chat/%5B%22gone%22%5D/action/say`, `{"args":[],"create":false}`, "actor_not_found", 0},
		{"non-protocol body", func() (any, error) {
			return nil, c.Actor("chat").GetOrCreate("x").Call(ctx, nil, "html")
		}, `/actors/chat/%5B%22x%22%5D/action/html`, `{"args":[],"create":true}`, "bad_response", 0},
		{"queue send with wait", func() (any, error) {
			_, err := c.Actor("chat").GetOrCreate("q").Send(ctx, "jobs", map[string]string{"a": "b"}, 1500*time.Millisecond)
			return nil, err
		}, `/actors/chat/%5B%22q%22%5D/queue/jobs`, `{"body":{"a":"b"},"wait":1500}`, "", 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			v, err := tc.do()
			var ae *Error
			if tc.wantCode == "" && err != nil {
				t.Fatal(err)
			}
			if tc.wantCode != "" && (!errors.As(err, &ae) || ae.Code != tc.wantCode) {
				t.Fatalf("err = %v, want code %s", err, tc.wantCode)
			}
			if gotPath != tc.path || gotBody != tc.body || gotAuth != "Bearer tok" || gotWorker != "actors-chat" {
				t.Errorf("path %q body %q auth %q worker %q", gotPath, gotBody, gotAuth, gotWorker)
			}
			if tc.wantID != 0 && v.(*struct{ ID int }).ID != tc.wantID {
				t.Errorf("value %+v", v)
			}
		})
	}
}

// fakeActor speaks the server side of the socket protocol: init, sub/unsub, action -> result, and
// an "event" push on every sub for "ping". dropFirst closes the first connection to test reconnect.
type fakeActor struct {
	conns, dropFirst int32
	mu               sync.Mutex
	query            []string
}

func (f *fakeActor) handler() http.Handler {
	return websocket.Server{Handshake: func(*websocket.Config, *http.Request) error { return nil }, Handler: func(ws *websocket.Conn) {
		n := atomic.AddInt32(&f.conns, 1)
		f.mu.Lock()
		f.query = append(f.query, ws.Request().URL.RawQuery+"|"+ws.Request().Header.Get("Authorization"))
		f.mu.Unlock()
		websocket.Message.Send(ws, `{"t":"init","connId":"c1"}`)
		for {
			var s string
			if websocket.Message.Receive(ws, &s) != nil {
				return
			}
			var m struct {
				T, Event, Name string
				ID             int
				Args           []json.RawMessage
			}
			json.Unmarshal([]byte(s), &m)
			switch m.T {
			case "sub":
				if m.Event == "ping" {
					websocket.Message.Send(ws, `{"t":"event","event":"ping","args":[{"n":1},"x"]}`)
				}
				if n == 1 && atomic.LoadInt32(&f.dropFirst) == 1 && m.Event == "ping" {
					time.Sleep(50 * time.Millisecond)
					return // drops the socket
				}
			case "action":
				if m.Name == "boom" {
					websocket.Message.Send(ws, `{"t":"result","id":`+itoa(m.ID)+`,"ok":false,"error":{"code":"user_error","message":"nope"}}`)
				} else {
					websocket.Message.Send(ws, `{"t":"result","id":`+itoa(m.ID)+`,"ok":true,"value":{"echo":`+string(m.Args[0])+`}}`)
				}
			}
		}
	}}
}

func itoa(i int) string { b, _ := json.Marshal(i); return string(b) }

func TestConn(t *testing.T) {
	f := &fakeActor{}
	srv := httptest.NewServer(f.handler())
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	h := New(srv.URL, WithToken("tok")).Actor("chat").GetOrCreate("r")
	cn, err := h.Connect(ctx, map[string]string{"user": "ann"})
	if err != nil {
		t.Fatal(err)
	}
	defer cn.Close()
	got := make(chan []json.RawMessage, 4)
	cn.On("ping", func(a []json.RawMessage) { got <- a })
	select {
	case a := <-got:
		if len(a) != 2 || string(a[0]) != `{"n":1}` {
			t.Fatalf("args %s", a)
		}
	case <-ctx.Done():
		t.Fatal("no event")
	}
	var out struct{ Echo string }
	if err := cn.Call(ctx, &out, "say", "hi"); err != nil || out.Echo != "hi" {
		t.Fatalf("call: %v %+v", err, out)
	}
	var ae *Error
	if err := cn.Call(ctx, nil, "boom"); !errors.As(err, &ae) || ae.Code != "user_error" {
		t.Fatalf("boom: %v", err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if q := f.query[0]; q != "params=%7B%22user%22%3A%22ann%22%7D|Bearer tok" {
		t.Errorf("query %q", q)
	}
}

func TestReconnectResubscribes(t *testing.T) {
	f := &fakeActor{dropFirst: 1}
	srv := httptest.NewServer(f.handler())
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cn, err := New(srv.URL).Actor("chat").GetOrCreate("r").Connect(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var events, closes atomic.Int32
	cn.OnClose(func() { closes.Add(1) })
	cn.On("ping", func([]json.RawMessage) { events.Add(1) })
	for events.Load() < 2 { // the second comes from the re-subscribe on the new socket
		select {
		case <-ctx.Done():
			t.Fatalf("events %d, conns %d", events.Load(), atomic.LoadInt32(&f.conns))
		case <-time.After(20 * time.Millisecond):
		}
	}
	if closes.Load() != 1 {
		t.Errorf("closes %d", closes.Load())
	}
	if err := cn.Call(ctx, nil, "say", 1); err != nil {
		t.Fatal(err)
	}
	cn.Close()
	var ae *Error
	if err := cn.Call(ctx, nil, "say", 1); !errors.As(err, &ae) || ae.Code != "connection_closed" {
		t.Errorf("after close: %v", err)
	}
}
