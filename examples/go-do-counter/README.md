# go-do-counter

Durable Objects from Go: one object per name, addressed with IDFromName, called with fetch. Same API as [do-counter](../do-counter), in Go with the [`worker`](../../sdk/go/worker) SDK (standard toolchain, standard library only).

## Uses

Durable Object namespace `COUNTER`.

## Build and run locally

```
workers/examples/go-do-counter/build.sh        # .dist/go.wasm + .dist/worker.js (Go 1.24+)
workerkit dev workers/examples/go-do-counter
```

Then `GET /hit/a ; GET /state/a ; GET /alarm/a?in=2` with the header `X-Worker: go-do-counter` (or the host name `go-do-counter.localhost`).

## Deploy it

```
workers/examples/go-do-counter/build.sh && DPLY_TOKEN=... workerkit deploy workers/examples/go-do-counter
```

`workerkit deploy` sends the `.wasm` next to `main` as a precompiled module.

## Notes

The `Counter` class is JavaScript (`glue/counter.js`, the same class as do-counter): defining a Durable Object class in Go is not supported, because the platform instantiates the class and calls into it with storage handles. Go addresses objects and calls them, by fetch or RPC (`stub.Call`).
