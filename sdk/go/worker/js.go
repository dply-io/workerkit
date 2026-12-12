//go:build js && wasm

package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"syscall/js"
	"time"
)

// Handlers are the entry points of a Worker; leave out the ones the Worker does not have.
type Handlers struct {
	Fetch     Handler
	Queue     func(ctx context.Context, env *Env, b *Batch) error
	Scheduled func(ctx context.Context, env *Env, e ScheduledEvent) error
	Tail      func(ctx context.Context, env *Env, events []TailEvent) error
}

// Handler answers a request. A returned error is a 500 with the message as text.
type Handler func(ctx context.Context, env *Env, r *Request) (*Response, error)

// Serve runs a fetch-only Worker: Run(Handlers{Fetch: h}).
func Serve(h Handler) { Run(Handlers{Fetch: h}) }

type ctxKey struct{}

// WaitUntil runs f in the background after the response is sent, keeping the Worker alive until it returns
// (the Go side of ctx.waitUntil). ctx is the one a handler was given.
func WaitUntil(ctx context.Context, f func()) {
	hold(1)
	js.Global().Get("__workerWaitUntil").Invoke(ctx.Value(ctxKey{}).(js.Value), newPromise(func(resolve, _ func(any)) {
		go func() { f(); hold(-1); resolve(nil) }()
	}))
}

// hold tells shim.js a Go task is running; the shim keeps every request that started alive until none are
// (see shim.js: workerd cancels a request's timers when it ends, and Go has one timer for all requests).
func hold(d int) { js.Global().Get("__workerHold").Invoke(d) }

// Run registers the handlers and parks the program (it never returns). shim.js calls them.
func Run(h Handlers) {
	reg := map[string]any{}
	add := func(name string, f func(ctx context.Context, env *Env, a js.Value) (any, error)) {
		reg[name] = js.FuncOf(func(_ js.Value, a []js.Value) any {
			env, jsctx := &Env{v: a[1]}, a[2]
			ctx := context.WithValue(context.Background(), ctxKey{}, jsctx) // ponytail: no cancellation when the client leaves
			return newPromise(func(resolve, reject func(any)) {
				go func() { // a goroutine per call: a handler may block on a binding while others run
					v, err := f(ctx, env, a[0])
					if err != nil {
						reject(js.Global().Get("Error").New(err.Error()))
						return
					}
					resolve(v)
				}()
			})
		})
	}
	if h.Fetch != nil {
		add("fetch", func(ctx context.Context, env *Env, a js.Value) (any, error) {
			res, err := h.Fetch(ctx, env, decodeRequest(a))
			if err != nil {
				res = Text(500, err.Error())
			}
			return encodeResponse(res), nil
		})
	}
	if h.Queue != nil {
		add("queue", func(ctx context.Context, env *Env, a js.Value) (any, error) {
			return nil, h.Queue(ctx, env, decodeBatch(a))
		})
	}
	if h.Scheduled != nil {
		add("scheduled", func(ctx context.Context, env *Env, a js.Value) (any, error) {
			return nil, h.Scheduled(ctx, env, ScheduledEvent{Cron: a.Get("cron").String(), ScheduledTime: time.UnixMilli(int64(a.Get("scheduledTime").Float()))})
		})
	}
	if h.Tail != nil {
		add("tail", func(ctx context.Context, env *Env, a js.Value) (any, error) {
			var ev []TailEvent
			err := json.Unmarshal([]byte(js.Global().Get("JSON").Call("stringify", a).String()), &ev)
			if err != nil {
				return nil, err
			}
			return nil, h.Tail(ctx, env, ev)
		})
	}
	js.Global().Set("__worker", js.ValueOf(reg))
	select {}
}

func newPromise(f func(resolve, reject func(any))) js.Value {
	var ex js.Func
	ex = js.FuncOf(func(_ js.Value, a []js.Value) any {
		f(func(v any) { a[0].Invoke(v) }, func(v any) { a[1].Invoke(v) })
		go ex.Release() // after this callback returns
		return nil
	})
	return js.Global().Get("Promise").New(ex)
}

func decodeRequest(v js.Value) *Request {
	r := &Request{Method: v.Get("method").String(), URL: v.Get("url").String(), Header: Header{}, Body: Bytes(v.Get("body"))}
	hs := v.Get("headers")
	for i := 0; i < hs.Length(); i++ {
		r.Header.Add(hs.Index(i).Index(0).String(), hs.Index(i).Index(1).String())
	}
	return r
}

func headerPairs(h Header) []any {
	hs := []any{}
	for k, vs := range h {
		for _, v := range vs {
			hs = append(hs, []any{k, v})
		}
	}
	return hs
}

func encodeResponse(r *Response) js.Value {
	if r.Status == 0 {
		r.Status = 200
	}
	return js.ValueOf(map[string]any{"status": r.Status, "headers": headerPairs(r.Header), "body": ToUint8Array(r.Body)})
}

// Bytes copies a Uint8Array or ArrayBuffer into Go memory (nil for null or undefined).
func Bytes(v js.Value) []byte {
	if v.IsNull() || v.IsUndefined() {
		return nil
	}
	if v.InstanceOf(js.Global().Get("ArrayBuffer")) {
		v = js.Global().Get("Uint8Array").New(v)
	}
	b := make([]byte, v.Get("length").Int())
	js.CopyBytesToGo(b, v)
	return b
}

// ToUint8Array copies b into a new Uint8Array (syscall/js cannot pass a []byte directly).
func ToUint8Array(b []byte) js.Value {
	u := js.Global().Get("Uint8Array").New(len(b))
	js.CopyBytesToJS(u, b)
	return u
}

// ToJS converts a Go value for a JS call: js.Value, nil, bool, numbers and strings as they are, []byte as a
// Uint8Array, maps and slices element by element, and anything else (structs) through JSON.
func ToJS(v any) js.Value {
	switch x := v.(type) {
	case js.Value:
		return x
	case js.Func:
		return x.Value
	case []byte:
		return ToUint8Array(x)
	case map[string]any:
		o := js.Global().Get("Object").New()
		for k, e := range x {
			o.Set(k, ToJS(e))
		}
		return o
	case []any:
		a := js.Global().Get("Array").New(len(x))
		for i, e := range x {
			a.SetIndex(i, ToJS(e))
		}
		return a
	case nil, bool, string, int, int32, int64, float32, float64, uint, uint32, uint64:
		return js.ValueOf(x)
	case time.Time:
		return js.Global().Get("Date").New(x.UnixMilli())
	}
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return js.Global().Get("JSON").Call("parse", string(b))
}

// FromJS decodes a JS value into out through JSON (JSON.stringify on the JS side); undefined leaves out alone.
func FromJS(v js.Value, out any) error {
	if v.IsUndefined() {
		return nil
	}
	return json.Unmarshal([]byte(js.Global().Get("JSON").Call("stringify", v).String()), out)
}

// Await blocks the calling goroutine until the promise v settles, or ctx ends. A value that is not a
// promise comes back as is. A rejection is an error carrying the JS message.
func Await(ctx context.Context, v js.Value) (js.Value, error) {
	if t := v.Type(); (t != js.TypeObject && t != js.TypeFunction) || v.Get("then").Type() != js.TypeFunction {
		return v, nil
	}
	type result struct {
		v   js.Value
		err error
	}
	ch := make(chan result, 1)
	ok := js.FuncOf(func(_ js.Value, a []js.Value) any { ch <- result{v: a[0]}; return nil })
	bad := js.FuncOf(func(_ js.Value, a []js.Value) any { ch <- result{err: jsError(a[0])}; return nil })
	v.Call("then", ok, bad)
	select {
	case r := <-ch:
		ok.Release()
		bad.Release()
		return r.v, r.err
	case <-ctx.Done(): // the funcs stay registered: JS may still call them
		return js.Undefined(), ctx.Err()
	}
}

func jsError(v js.Value) error {
	if v.Type() == js.TypeObject {
		if m := v.Get("message"); m.Type() == js.TypeString {
			return errors.New(m.String())
		}
	}
	return errors.New(js.Global().Get("String").Invoke(v).String())
}

// Env is the Worker's env: its bindings and variables.
type Env struct{ v js.Value }

// Var is a string variable or secret ("" if unset).
func (e *Env) Var(name string) string {
	if v := e.v.Get(name); v.Type() == js.TypeString {
		return v.String()
	}
	return ""
}

// Value is any env entry as JS (a version-metadata object, a JSON variable); FromJS decodes it.
func (e *Env) Value(name string) js.Value { return e.v.Get(name) }

// Binding is any binding by name, for the generic call. Typed wrappers (KV, R2, ...) are built on it.
func (e *Env) Binding(name string) Binding { return Binding{e.v.Get(name), name} }

// Binding is a JS binding object. Call reaches any method of any binding, so one with no typed wrapper
// yet is still usable.
type Binding struct {
	v    js.Value
	name string
}

// Value is the underlying JS object.
func (b Binding) Value() js.Value { return b.v }

// Call invokes method with args (see ToJS) and awaits the result if it is a promise. A JS exception
// or a rejection comes back as an error.
func (b Binding) Call(ctx context.Context, method string, args ...any) (v js.Value, err error) {
	if b.v.Type() != js.TypeObject && b.v.Type() != js.TypeFunction {
		return js.Undefined(), errors.New("binding " + b.name + " is not configured")
	}
	defer func() {
		if r := recover(); r != nil {
			v, err = js.Undefined(), fmt.Errorf("binding %s.%s: %v", b.name, method, r)
		}
	}()
	jsArgs := make([]any, len(args))
	for i, a := range args {
		jsArgs[i] = ToJS(a)
	}
	return Await(ctx, b.v.Call(method, jsArgs...))
}

// CallJSON is Call with the result decoded from JSON into out.
func (b Binding) CallJSON(ctx context.Context, out any, method string, args ...any) error {
	v, err := b.Call(ctx, method, args...)
	if err != nil {
		return err
	}
	return FromJS(v, out)
}

// ReadAll buffers a ReadableStream (or anything `new Response(x)` accepts) into memory.
func ReadAll(ctx context.Context, stream js.Value) ([]byte, error) {
	ab, err := Await(ctx, js.Global().Get("Response").New(stream).Call("arrayBuffer"))
	return Bytes(ab), err
}
