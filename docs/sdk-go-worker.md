# Go Workers with bindings

Write a Worker in Go, with the same bindings as a JavaScript one: KV, R2, D1, queues, the Cache API, service bindings, Durable Object stubs, Workers AI, Analytics Engine, rate limits, Secrets Store, Hyperdrive, email, Workflows, Browser, static assets, dispatch namespaces, Worker Loader, and the `queue`, `scheduled` and `tail` handlers. Standard Go toolchain (1.24 or newer), standard library only, no TinyGo, no downloads. The package is `github.com/dply-io/workerkit/sdk/go/worker`; every [binding page](/docs/binding-kv) has a Go tab and each has a runnable example in `examples/go-*`.

```go
package main

import (
	"context"
	"strconv"

	"github.com/dply-io/workerkit/sdk/go/worker"
)

func main() {
	worker.Serve(func(ctx context.Context, env *worker.Env, r *worker.Request) (*worker.Response, error) {
		kv := env.KV("KV")
		v, _, err := kv.Get(ctx, "n")
		if err != nil {
			return nil, err
		}
		n, _ := strconv.Atoi(v)
		n++
		if err := kv.Put(ctx, "n", strconv.Itoa(n), nil); err != nil {
			return nil, err
		}
		return worker.Text(200, "hits: "+strconv.Itoa(n)+"\n"), nil
	})
}
```

Binding calls block the goroutine that makes them, so Go code reads like ordinary blocking code; a handler returning an error answers 500 with the message.

## Build, run, deploy

`sdk/go/worker/build.sh <dir>` builds `<dir>/go` with `GOOS=js GOARCH=wasm` and writes `<dir>/.dist/go.wasm` and `<dir>/.dist/worker.js` (Go's own `wasm_exec.js`, the SDK's `shim.js`, and any JavaScript in `<dir>/glue/*.js`). Point `main` at `.dist/worker.js`:

```toml
name = "go-kv"
main = ".dist/worker.js"
compatibility_date = "2025-01-01"

[[kv_namespaces]]
binding = "KV"
id = "kv1"
```

```
examples/go-kv/build.sh
workerkit dev examples/go-kv          # local
DPLY_TOKEN=... workerkit deploy examples/go-kv
```

Every `*.wasm` in the same directory as `main` is a precompiled module: workerkit stores it beside the script, lists it as a `wasm` module in the workerd config and `deploy` sends it in the PUT body (`"modules": {"go.wasm": "<base64>"}`). The shim imports it (`import mod from "./go.wasm"`) because workerd refuses to compile wasm from bytes. The same path is how a Rust (workers-rs) Worker will load. Modules are not part of `workerkit deploy --example`: that list is embedded in the binary and wasm is built, never committed.

On the hosted engine a pod gets its files from one Kubernetes Secret (1 MiB), which a 3 MB Go module does not fit. The module is therefore fetched by an init container from the binding gateway with the pod's token into the emptyDir the pod runs from (`workersaas/modules.go`; it needs `WORKERS_SYNC_IMAGE`, the host's own image, as actor state does).

## Handlers

`worker.Run(worker.Handlers{...})` takes any of these; `worker.Serve(h)` is `Run` with only `Fetch`.

| Handler | Signature |
|---|---|
| `Fetch` | `func(ctx, env *Env, r *Request) (*Response, error)` |
| `Queue` | `func(ctx, env *Env, b *Batch) error`; a message has `Ack()`, `Retry(delay)`, `Body` (JSON), `Attempts` |
| `Scheduled` | `func(ctx, env *Env, e ScheduledEvent) error` (`Cron`, `ScheduledTime`) |
| `Tail` | `func(ctx, env *Env, events []TailEvent) error` |

A `Request` has `Method`, `URL` (absolute), `Header`, `Body` (read in full), `Parse()` and `Query(name)`. A `Response` has `Status`, `Header`, `Body`; `worker.Text(status, s)` and `worker.JSON(status, v)` build one. Headers are lower case.

`worker.WaitUntil(ctx, func())` runs work after the response, like `ctx.waitUntil`.

## Bindings

Each is `env.<Binding>(name)`, with the name from `wrangler.toml`. Methods take `ctx` first.

| Binding | Go |
|---|---|
| KV | `env.KV(n)`: `Get`, `GetBytes`, `Put(ctx, key, val, *PutOptions)`, `PutBytes`, `Delete`, `List(ListOptions)` |
| R2 | `env.R2(n)`: `Get(ctx, key, rangeHeader)`, `Head`, `Put(ctx, key, []byte, *R2PutOptions)`, `Delete(keys...)`, `List(R2ListOptions)`, `CreateMultipartUpload` then `UploadPart`, `Complete`. Bodies are buffered |
| D1 | `env.D1(n)`: `Exec`, `Prepare(sql).Bind(args...)` then `All`, `Run`, `First(ctx, &row)`; `Batch(ctx, stmts...)` |
| Queues (producer) | `env.Queue(n)`: `Send(ctx, body, delay)`, `SendBatch(ctx, QueueMessage...)` |
| Cache API | `worker.DefaultCache()`, `worker.OpenCache(ctx, name)`: `Match`, `Put`, `Delete` (by URL) |
| Service bindings | `env.Fetcher(n)`: `Fetch(ctx, *Request)`, `Get(ctx, url)`; RPC with `Binding.Call(ctx, "method", args...)` |
| Static assets | `env.Fetcher("ASSETS").Get(ctx, "http://assets/path")` |
| Dispatch namespaces | `env.Dispatch(n).Get(ctx, name)` returns a `Fetcher` |
| Durable Objects | `env.DurableObjects(n)`: `IDFromName`, `IDFromString`, `NewUniqueID`, `Get(ctx, id)` returns a `Fetcher`; `Fetch` and RPC `Call` |
| Workers AI | `env.AI(n)`: `Run(ctx, model, input, &out)`, `RunText` (a streamed answer, buffered) |
| Analytics Engine | `env.Analytics(n).WriteDataPoint(DataPoint{Indexes, Blobs, Doubles})` |
| Rate limit | `env.RateLimit(n).Limit(ctx, key)` returns `ok` |
| Secrets Store | `env.Secret(n).Get(ctx)` |
| Hyperdrive | `env.Hyperdrive(n)`: `Host`, `Port`, `User`, `Password`, `Database`, `ConnectionString` |
| Email | `env.Email(n)`: `Send(ctx, Mail)`, `SendRaw(ctx, from, to, mime)` |
| Workflows | `env.Workflow(n)`: `Create(ctx, id, params)`, `Get`, then `Status`, `SendEvent`, `Pause`, `Resume`, `Terminate` |
| Browser | `env.Fetcher(n)` with `WebSocket(ctx, url)` for the DevTools socket (`In` channel, `Send`, `Close`) |
| Worker Loader | `env.Loader(n).Get(ctx, id, WorkerCode{...})` returns a `Fetcher` |
| Variables, secrets, version metadata | `env.Var(name)`; `worker.FromJS(env.Value(name), &out)` |

Anything without a typed wrapper (a new binding, a method not covered) is reachable with `env.Binding(name).Call(ctx, method, args...)`. Arguments convert as `worker.ToJS` says (strings, numbers, `[]byte` as a `Uint8Array`, `time.Time` as a `Date`, maps and slices, any value through JSON, `js.Value`); `CallJSON` decodes the answer into a Go value; the answer is also available as a `syscall/js` `js.Value`. A rejected promise or a JS exception is a Go error.

## What stays in JavaScript

Go cannot define a class the platform instantiates, so these are written in JavaScript and sit in `glue/*.js`, which `build.sh` appends to `worker.js`: a Durable Object class (and its facets), a `WorkflowEntrypoint`, a `WorkerEntrypoint` (RPC target), and `import { EmailMessage } from "cloudflare:email"` for `SendRaw`. The Go Worker addresses and calls all of them. `go-do-counter`, `go-workflow-demo` and `go-send-email` show it.

## Limits

- **Hyperdrive gives the connection details, not a connection.** The standard library has no Postgres or MySQL client; a pure-Go driver over the Worker's `connect()` sockets is the missing piece.
- **Bodies are buffered.** R2 objects, request and response bodies and AI streams are read into memory before Go sees them.
- **No cancellation** when a client disconnects: `ctx` is never cancelled; use `context.WithTimeout`.
- **D1 is written and type-checked but was not run** (it needs a SQLD server).
- **Size and start-up.** The module is 3.5 to 4.3 MB (about 1.0 to 1.2 MB gzipped; `-ldflags="-s -w"` is on): the Go runtime and `syscall/js` alone are 1.9 MB, `encoding/json` adds 0.4 MB, `fmt` 0.3 MB, `net/url` 0.4 MB. The first request after a cold start takes about 60 ms against 30 ms for JavaScript; warm requests 2.5 ms against 1.5 ms.

## How it works

`wasm_exec.js` (Go's own, unpatched) starts the program on the first request; `Run` registers the handlers on `globalThis.__worker` and parks. The shim calls them with the request, `env` and `ctx`. A binding method returns a promise; `Await` blocks the goroutine on a channel that a JS `.then` callback fills.

Overlapping requests share one Go scheduler and so one JS timer (`time.Sleep`, `context.WithTimeout`). workerd cancels a request's timers when it ends, and cancels a request as hung when nothing of its own is pending, so the shim does two things: every request keeps a timer of its own while Go runs it, and every request that ran Go stays alive (`ctx.waitUntil`, polled with its own timer) until no Go call is in flight. Eight overlapping `/slow` requests of 50 to 800 ms all finish in the time of the longest one (see `go-kv` in `scripts/conformance.mjs`).
