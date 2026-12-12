package actors

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/websocket"
)

// Conn is a WebSocket connection to one actor: events pushed with c.broadcast, and actions over the
// socket. It reconnects with backoff (250 ms doubling to 10 s) and re-subscribes its events.
type Conn struct {
	h      *Handle
	wsURL  string
	cfg    func() (*websocket.Config, error)
	mu     sync.Mutex // guards everything below
	ws     *websocket.Conn
	ready  chan struct{} // closed while connected
	subs   map[string]map[int]func([]json.RawMessage)
	opens  map[int]func()
	closes map[int]func()
	pend   map[int]chan frame
	nextID int
	closed bool
	wmu    sync.Mutex // serialises writes
	done   chan struct{}
	quit   chan struct{} // closed by Close: ends a reconnect sleep
}

type frame struct {
	T     string            `json:"t"`
	ID    int               `json:"id"`
	Event string            `json:"event"`
	Args  []json.RawMessage `json:"args"`
	OK    bool              `json:"ok"`
	Value json.RawMessage   `json:"value"`
	Error *Error            `json:"error"`
}

// Connect opens the WebSocket (params reach onBeforeConnect / createConnState) and returns once it is
// open. ctx bounds only that first dial.
func (h *Handle) Connect(ctx context.Context, params any) (*Conn, error) {
	u, err := url.Parse(h.root() + "/connect")
	if err != nil {
		return nil, err
	}
	u.Scheme = strings.Replace(u.Scheme, "http", "ws", 1)
	q := url.Values{}
	if params != nil {
		b, err := json.Marshal(params)
		if err != nil {
			return nil, err
		}
		q.Set("params", string(b))
	}
	u.RawQuery = q.Encode()
	cn := &Conn{h: h, wsURL: u.String(), ready: make(chan struct{}), subs: map[string]map[int]func([]json.RawMessage){},
		opens: map[int]func(){}, closes: map[int]func(){}, pend: map[int]chan frame{}, nextID: 1, done: make(chan struct{}), quit: make(chan struct{})}
	cn.cfg = func() (*websocket.Config, error) {
		cfg, err := websocket.NewConfig(cn.wsURL, "http://localhost")
		if err != nil {
			return nil, err
		}
		for k, v := range h.c.header {
			cfg.Header[k] = v
		}
		if h.c.token != "" {
			cfg.Header.Set("Authorization", "Bearer "+h.c.token)
		}
		return cfg, nil
	}
	ws, err := cn.dial(ctx)
	if err != nil {
		return nil, err
	}
	cn.attach(ws)
	go cn.run(ws)
	return cn, nil
}

func (cn *Conn) dial(ctx context.Context) (*websocket.Conn, error) {
	cfg, err := cn.cfg()
	if err != nil {
		return nil, err
	}
	type res struct {
		ws  *websocket.Conn
		err error
	}
	ch := make(chan res, 1)
	go func() { ws, err := websocket.DialConfig(cfg); ch <- res{ws, err} }()
	select {
	case r := <-ch:
		return r.ws, r.err
	case <-ctx.Done():
		go func() { // do not leak a socket that connects after we gave up
			if r := <-ch; r.ws != nil {
				r.ws.Close()
			}
		}()
		return nil, ctx.Err()
	}
}

// attach makes ws current, subscribes the registered events and releases waiters. The server's init
// frame is read by run.
func (cn *Conn) attach(ws *websocket.Conn) {
	cn.mu.Lock()
	if cn.closed { // Close raced the dial: read returns at once
		cn.mu.Unlock()
		ws.Close()
		return
	}
	cn.ws = ws
	events := make([]string, 0, len(cn.subs))
	for ev := range cn.subs {
		events = append(events, ev)
	}
	cn.mu.Unlock()
	for _, ev := range events {
		cn.write(ws, map[string]any{"t": "sub", "event": ev})
	}
	cn.mu.Lock()
	close(cn.ready)
	fns := make([]func(), 0, len(cn.opens))
	for _, f := range cn.opens {
		fns = append(fns, f)
	}
	cn.mu.Unlock()
	for _, f := range fns {
		f()
	}
}

func (cn *Conn) write(ws *websocket.Conn, v any) error {
	b, _ := json.Marshal(v)
	cn.wmu.Lock()
	defer cn.wmu.Unlock()
	return websocket.Message.Send(ws, string(b))
}

func (cn *Conn) run(ws *websocket.Conn) {
	defer close(cn.done)
	for attempt := 0; ; {
		cn.read(ws)
		cn.mu.Lock()
		for id, p := range cn.pend {
			p <- frame{Error: &Error{Code: "connection_lost", Message: "connection closed"}}
			delete(cn.pend, id)
		}
		if cn.closed {
			cn.mu.Unlock()
			return
		}
		cn.ready = make(chan struct{})
		fns := make([]func(), 0, len(cn.closes))
		for _, f := range cn.closes {
			fns = append(fns, f)
		}
		cn.mu.Unlock()
		for _, f := range fns {
			f()
		}
		for {
			d := 250 * time.Millisecond << min(attempt, 6)
			attempt++
			select {
			case <-time.After(min(d, 10*time.Second)):
			case <-cn.quit:
				return
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			nws, err := cn.dial(ctx)
			cancel()
			if err == nil {
				cn.mu.Lock()
				stop := cn.closed
				cn.mu.Unlock()
				if stop {
					nws.Close()
					return
				}
				ws, attempt = nws, 0
				cn.attach(ws)
				break
			}
		}
	}
}

func (cn *Conn) read(ws *websocket.Conn) {
	for {
		var s string
		if websocket.Message.Receive(ws, &s) != nil {
			return
		}
		var f frame
		if json.Unmarshal([]byte(s), &f) != nil {
			continue
		}
		switch f.T {
		case "event":
			cn.mu.Lock()
			var fns []func([]json.RawMessage)
			for _, fn := range cn.subs[f.Event] {
				fns = append(fns, fn)
			}
			cn.mu.Unlock()
			for _, fn := range fns {
				fn(f.Args)
			}
		case "result":
			cn.mu.Lock()
			p := cn.pend[f.ID]
			delete(cn.pend, f.ID)
			cn.mu.Unlock()
			if p != nil {
				if !f.OK && f.Error == nil {
					f.Error = &Error{Code: "error", Message: "error"}
				}
				p <- f
			}
		}
	}
}

var seq struct {
	sync.Mutex
	n int
}

func nextHook() int { seq.Lock(); defer seq.Unlock(); seq.n++; return seq.n }

// On subscribes to an event (c.broadcast(event, ...args) in the actor). fn runs on the read goroutine,
// one event at a time: do not block in it. The returned func unsubscribes.
func (cn *Conn) On(event string, fn func(args []json.RawMessage)) (off func()) {
	id := nextHook()
	cn.mu.Lock()
	m := cn.subs[event]
	first := m == nil
	if first {
		m = map[int]func([]json.RawMessage){}
		cn.subs[event] = m
	}
	m[id] = fn
	ws, live := cn.ws, isOpen(cn.ready)
	cn.mu.Unlock()
	if first && live {
		cn.write(ws, map[string]any{"t": "sub", "event": event})
	}
	return func() {
		cn.mu.Lock()
		delete(m, id)
		empty := len(m) == 0
		if empty {
			delete(cn.subs, event)
		}
		ws, live := cn.ws, isOpen(cn.ready)
		cn.mu.Unlock()
		if empty && live {
			cn.write(ws, map[string]any{"t": "unsub", "event": event})
		}
	}
}

func isOpen(ch chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

// OnOpen runs fn each time the socket (re)connects; OnClose each time it drops unexpectedly.
func (cn *Conn) OnOpen(fn func()) (off func())  { return cn.hook(cn.opens, fn) }
func (cn *Conn) OnClose(fn func()) (off func()) { return cn.hook(cn.closes, fn) }

func (cn *Conn) hook(m map[int]func(), fn func()) func() {
	id := nextHook()
	cn.mu.Lock()
	m[id] = fn
	cn.mu.Unlock()
	return func() { cn.mu.Lock(); delete(m, id); cn.mu.Unlock() }
}

// Action calls an action over the socket (the action sees c.conn) and returns the raw JSON result.
// While reconnecting it waits for the socket or ctx.
func (cn *Conn) Action(ctx context.Context, name string, args ...any) (json.RawMessage, error) {
	if args == nil {
		args = []any{}
	}
	cn.mu.Lock()
	if cn.closed {
		cn.mu.Unlock()
		return nil, &Error{Code: "connection_closed", Message: "connection closed"}
	}
	ready := cn.ready
	cn.mu.Unlock()
	select {
	case <-ready:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	p := make(chan frame, 1)
	cn.mu.Lock()
	id := cn.nextID
	cn.nextID++
	cn.pend[id] = p
	ws := cn.ws
	cn.mu.Unlock()
	if err := cn.write(ws, map[string]any{"t": "action", "id": id, "name": name, "args": args}); err != nil {
		cn.mu.Lock()
		delete(cn.pend, id)
		cn.mu.Unlock()
		return nil, &Error{Code: "connection_lost", Message: err.Error()}
	}
	select {
	case f := <-p:
		if f.Error != nil {
			return nil, f.Error
		}
		return f.Value, nil
	case <-ctx.Done():
		cn.mu.Lock()
		delete(cn.pend, id)
		cn.mu.Unlock()
		return nil, ctx.Err()
	}
}

// Call is Action plus decoding the result into out (nil to discard).
func (cn *Conn) Call(ctx context.Context, out any, name string, args ...any) error {
	raw, err := cn.Action(ctx, name, args...)
	return decode(raw, out, err)
}

// Close ends the connection for good (no reconnect) and fails pending actions with connection_closed.
func (cn *Conn) Close() error {
	cn.mu.Lock()
	if cn.closed {
		cn.mu.Unlock()
		return nil
	}
	cn.closed = true
	for id, p := range cn.pend {
		p <- frame{Error: &Error{Code: "connection_closed", Message: "connection closed"}}
		delete(cn.pend, id)
	}
	ws := cn.ws
	cn.mu.Unlock()
	close(cn.quit)
	if ws != nil {
		ws.Close()
	}
	<-cn.done
	return nil
}
