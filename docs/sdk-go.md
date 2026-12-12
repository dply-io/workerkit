# Go SDK for workerkit actors and streams

Two packages in the workerkit module, standard library only apart from `golang.org/x/net/websocket` (for the actor socket):

```
go get github.com/dply-io/workerkit/sdk/go/actors
go get github.com/dply-io/workerkit/sdk/go/streams
```

They have the same shape as the JavaScript client (`@workerkit/actors/client`) and talk to the same wire protocol: a local workerkit worker, or the hosted actor API (`https://actors.workers.base.dply.io/v1/<worker>`, with a project token).

## Quickstart

Start the chat example (an actor with a `say` action, a `history` action and a `message` event), then:

```go
c := actors.New("http://127.0.0.1:8100", actors.WithHeader("X-Worker", "actors-chat"))
room := c.Actor("chat").GetOrCreate("lobby") // get or create by key; no request yet

var m struct{ ID int; Who, Text string }
err := room.Call(ctx, &m, "say", "ann", "hi") // an action over HTTP, result decoded into m

conn, err := room.Connect(ctx, nil)           // a WebSocket
defer conn.Close()
conn.On("message", func(args []json.RawMessage) { /* c.broadcast("message", ...) in the actor */ })
err = conn.Call(ctx, nil, "say", "ann", "over the socket")
```

Hosted: `actors.New("https://actors.workers.base.dply.io/v1/actors-chat", actors.WithToken(tok))`. The token goes as a Bearer header on HTTP calls and on the WebSocket upgrade, never in the URL. Locally, `workerkit serve` routes by an `X-Worker: <name>` header (or the `<name>.localhost` host), hence `WithHeader`.

## actors

| | |
|---|---|
| `New(url, ...Option) *Client` | options: `WithToken`, `WithHeader`, `WithHTTPClient` |
| `c.Actor(name)` | an actor definition, the name given to `setup({use: {name: ...}})` |
| `.GetOrCreate(key ...string) *Handle` | creates on first use; the key is a list of strings (none means `[]`) |
| `.Get(key ...string)` | never creates: fails with code `actor_not_found` |
| `h.WithInput(v)` | input for `createState` / `onCreate` when this call creates the actor |
| `h.Action(ctx, name, args...)` / `h.Call(ctx, &out, name, args...)` | an action over HTTP: raw JSON / decoded |
| `h.Send(ctx, queue, body, wait)` | put a message on the actor's queue; with `wait > 0` blocks until a consumer calls `complete(value)` and returns it (code `timeout` otherwise) |
| `h.RequestURL()` | the actor's `onRequest` endpoint, what `streams.Open` takes |
| `h.Connect(ctx, params) (*Conn, error)` | opens the socket; `params` reach `onBeforeConnect` / `createConnState` |
| `conn.On(event, fn) (off func())` | subscribe; `fn` gets the broadcast args as `[]json.RawMessage` and runs on the read goroutine, so do not block in it |
| `conn.Action` / `conn.Call` | an action over the socket (the action sees `c.conn`); while reconnecting they wait for the socket or `ctx` |
| `conn.OnOpen(fn)` / `conn.OnClose(fn)` | each (re)connect / each unexpected drop |
| `conn.Close()` | ends it for good; pending calls fail with `connection_closed` |

The connection reconnects by itself (250 ms doubling to 10 s) and re-subscribes its events. Calls in flight when the socket drops fail with `connection_lost`.

Errors from an actor (`UserError`, unknown action, ...) and from the gateway are `*actors.Error{Code, Message, Metadata}`; use `errors.As`. A response that is not the actor protocol (a proxy page) is code `bad_response`.

## streams

`streams` speaks the Durable Streams HTTP protocol served by `@workerkit/streams`, so a stream is an actor's request endpoint:

```go
s := streams.Open(room.RequestURL(), streams.WithToken(tok), streams.WithHeader("X-Worker", "actors-workflow"))
s.Create(ctx, streams.CreateOpts{ContentType: "application/json"})
s.AppendJSON(ctx, map[string]any{"n": 1}, streams.AppendOpts{})
page, _ := s.Read(ctx, "-1", streams.ReadOpts{})        // page.Items for JSON streams, page.Data otherwise
s.Tail(ctx, "now", func(r streams.Record) error { ... }) // long-poll loop until ctx ends
s.SSE(ctx, page.NextOffset, func(e streams.SSEEvent) error { ... })
```

`Create`, `Append` (`Seq`, idempotent `Producer{ID, Epoch, Seq}`, `Close`), `AppendJSON`, `Head`, `Read` (`Live: "long-poll"`, `Cursor`), `Tail`, `SSE`, `Delete`. Offsets are opaque strings: `"-1"` is the start, `"now"` the tail. `Tail` backs off on network errors and ends when the stream closes or is deleted. `SSE` returns when the server ends the response (about a minute); resume from the last `Control.StreamNextOffset`. Non-success responses are `*streams.HTTPError{Status, Body}`.

## Examples

All under `examples/`, each runs against a local workerkit (`WORKERD_BIN` set; `workerkit serve --dir examples/actors-chat --addr 127.0.0.1:8100`):

| | |
|---|---|
| `go-chat-client` | drives `actors-chat`: an action over HTTP, one over the socket, live `message` events, history |
| `go-state-store` | a `net/http` guestbook whose only storage is an actor (one actor per book, SQLite inside) |
| `go-streams` | long-poll tail released by an append, a read, and SSE, on the `log` actor of `actors-workflow` |
| `go-wasm-worker` | Go compiled to WASI and run as a Worker on workerd (see below) |

`go run ./examples/go-chat-client -url http://127.0.0.1:8100 -worker actors-chat`; the hosted API takes `-url https://actors.workers.base.dply.io/v1/actors-chat` with `DPLY_ACTORS_TOKEN` set and no `-worker`.

## A Go Worker on workerd

Standard Go runs inside workerd: `GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared` makes a WASI reactor whose `//go:wasmexport` functions a small JS shim calls (strings pass through `alloc`/`handle`/`free` exports; the shim implements the dozen WASI imports Go needs). No TinyGo and no `wasm_exec.js`. `sh examples/go-wasm-worker/run.sh` builds it and serves it from bare workerd on `127.0.0.1:18095`; the module is 3.4 MB.

It does not run through `workerkit serve` or the deploy API yet, for two reasons that need a host change, not new tools:

1. workerd refuses `new WebAssembly.Module(bytes)` ("Wasm code generation disallowed by embedder"), so the wasm must be a precompiled module, `(name = "./go.wasm", wasm = embed "go.wasm")` in the worker's `modules`.
2. `workerd/workerd.go` (`Params.modules`) emits only `dply-wrap.js` and the one `worker.js`, and the deploy API carries a single script. Needed: a `modules` list (script plus `.wasm` files) in the deploy payload and in the generated config, and `import mod from "./go.wasm"` resolving to it. Wrangler's `rules`/`find_additional_modules` would be the natural way to declare it.

Until then the Go part of an app can run beside a worker as a normal Go service, as `go-state-store` does.
