//go:build js && wasm

package worker

import (
	"context"
	"errors"
	"syscall/js"
)

// Fetcher is a binding with a fetch method: a service binding, the static assets binding, a dispatch
// namespace's worker, a Durable Object stub, a Worker Loader entrypoint or the Browser binding.
type Fetcher struct{ Binding }

// Fetcher returns the fetch-capable binding bound as name (service, ASSETS, BROWSER, ...).
func (e *Env) Fetcher(name string) Fetcher { return Fetcher{e.Binding(name)} }

func jsRequest(r *Request) js.Value {
	init := map[string]any{"method": r.Method, "headers": headerPairs(r.Header)}
	if len(r.Body) > 0 && r.Method != "GET" && r.Method != "HEAD" {
		init["body"] = r.Body
	}
	return js.Global().Get("Request").New(r.URL, ToJS(init))
}

func decodeJSResponse(ctx context.Context, v js.Value) (*Response, error) {
	res := &Response{Status: v.Get("status").Int(), Header: Header{}}
	pairs := js.Global().Get("Array").Call("from", v.Get("headers"))
	for i := 0; i < pairs.Length(); i++ {
		res.Header.Add(pairs.Index(i).Index(0).String(), pairs.Index(i).Index(1).String())
	}
	ab, err := Await(ctx, v.Call("arrayBuffer"))
	res.Body = Bytes(ab)
	return res, err
}

// Fetch sends r (URL absolute) and buffers the whole reply.
func (f Fetcher) Fetch(ctx context.Context, r *Request) (*Response, error) {
	v, err := f.Call(ctx, "fetch", jsRequest(r))
	if err != nil {
		return nil, err
	}
	return decodeJSResponse(ctx, v)
}

// Get is Fetch of a GET to rawURL.
func (f Fetcher) Get(ctx context.Context, rawURL string) (*Response, error) {
	return f.Fetch(ctx, &Request{Method: "GET", URL: rawURL, Header: Header{}})
}

// Dispatch is a dispatch namespace binding.
type Dispatch struct{ Binding }

// Dispatch returns the dispatch namespace bound as name.
func (e *Env) Dispatch(name string) Dispatch { return Dispatch{e.Binding(name)} }

// Get returns the namespace's worker called name; an unknown name fails on the first fetch.
func (d Dispatch) Get(ctx context.Context, name string) (Fetcher, error) {
	v, err := d.Call(ctx, "get", name)
	return Fetcher{Binding{v, "dispatch/" + name}}, err
}

// DurableObjects is a Durable Object namespace binding. Defining an object's class stays in JS (see the
// do-counter example); Go workers address objects, call their fetch and call their RPC methods.
type DurableObjects struct{ Binding }

// DurableObjects returns the Durable Object namespace bound as name.
func (e *Env) DurableObjects(name string) DurableObjects { return DurableObjects{e.Binding(name)} }

// ID is a Durable Object id.
type ID struct{ v js.Value }

// IDFromName is the id every call with the same name gets.
func (d DurableObjects) IDFromName(ctx context.Context, name string) (ID, error) {
	v, err := d.Call(ctx, "idFromName", name)
	return ID{v}, err
}

// IDFromString parses an id from its String form.
func (d DurableObjects) IDFromString(ctx context.Context, s string) (ID, error) {
	v, err := d.Call(ctx, "idFromString", s)
	return ID{v}, err
}

// NewUniqueID makes a fresh id.
func (d DurableObjects) NewUniqueID(ctx context.Context) (ID, error) {
	v, err := d.Call(ctx, "newUniqueId")
	return ID{v}, err
}

// String is the id's hex form.
func (i ID) String() string { return i.v.Call("toString").String() }

// Get returns the stub of the object with id: Fetch it, or Call its RPC methods.
func (d DurableObjects) Get(ctx context.Context, id ID) (Fetcher, error) {
	v, err := d.Call(ctx, "get", id.v)
	return Fetcher{Binding{v, "durable object"}}, err
}

// Loader is a Worker Loader binding: run code that arrives at runtime in its own isolate.
type Loader struct{ Binding }

// Loader returns the Worker Loader bound as name.
func (e *Env) Loader(name string) Loader { return Loader{e.Binding(name)} }

// WorkerCode is the code Loader.Get runs.
type WorkerCode struct {
	CompatibilityDate string            `json:"compatibilityDate"`
	MainModule        string            `json:"mainModule"`
	Modules           map[string]string `json:"modules"`
	Env               map[string]any    `json:"env,omitempty"`
	NoNetwork         bool              `json:"-"` // globalOutbound: null, the code gets no network
}

// Get returns the worker cached under id, loading code on first use. The entrypoint is the default one.
func (l Loader) Get(ctx context.Context, id string, code WorkerCode) (Fetcher, error) {
	cb := js.FuncOf(func(js.Value, []js.Value) any {
		o := ToJS(code)
		if code.NoNetwork {
			o.Set("globalOutbound", js.Null())
		}
		return o
	})
	v, err := l.Call(ctx, "get", id, cb)
	if err != nil {
		cb.Release()
		return Fetcher{}, err
	}
	ep := v.Call("getEntrypoint")
	return Fetcher{Binding{ep, "loader/" + id}}, nil
}

var errNoSocket = errors.New("the reply carried no webSocket")

// WebSocket is the client end of a socket a Fetcher upgraded (the Browser binding's DevTools one).
type WebSocket struct {
	v    js.Value
	In   chan string // text messages; closed when the socket closes
	keep []js.Func
}

// WebSocket upgrades rawURL (Upgrade: websocket) and returns the open socket.
func (f Fetcher) WebSocket(ctx context.Context, rawURL string) (*WebSocket, error) {
	r := &Request{Method: "GET", URL: rawURL, Header: Header{"upgrade": {"websocket"}}}
	v, err := f.Call(ctx, "fetch", jsRequest(r))
	if err != nil {
		return nil, err
	}
	sock := v.Get("webSocket")
	if sock.IsNull() || sock.IsUndefined() {
		return nil, errNoSocket
	}
	w := &WebSocket{v: sock, In: make(chan string, 64)}
	msg := js.FuncOf(func(_ js.Value, a []js.Value) any { w.In <- a[0].Get("data").String(); return nil })
	cls := js.FuncOf(func(js.Value, []js.Value) any { close(w.In); return nil })
	w.keep = []js.Func{msg, cls}
	sock.Call("addEventListener", "message", msg)
	sock.Call("addEventListener", "close", cls)
	sock.Call("accept")
	return w, nil
}

// Send writes a text message.
func (w *WebSocket) Send(s string) { w.v.Call("send", s) }

// Close closes the socket.
func (w *WebSocket) Close() { w.v.Call("close") }
