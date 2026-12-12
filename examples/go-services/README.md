# go-services

A Go worker calling a JS one through service bindings: fetch, RPC (including Date, bytes, undefined), a named entrypoint with props, an error thrown across the binding. Same API as [services](../services), in Go with the [`worker`](../../sdk/go/worker) SDK (standard toolchain, standard library only).

## Uses

service bindings `BACK`, `GREETER`.

## Build and run locally

```
workers/examples/go-services/build.sh        # .dist/go.wasm + .dist/worker.js (Go 1.24+)
workerkit dev workers/examples/go-services
```

Then `GET /fetch ; /add ; /types ; /greet ; /boom` with the header `X-Worker: go-services` (or the host name `go-services.localhost`).

## Deploy it

```
workers/examples/go-services/build.sh && DPLY_TOKEN=... workerkit deploy workers/examples/go-services
```

`workerkit deploy` sends the `.wasm` next to `main` as a precompiled module.

## Notes

The callee is the JS worker `examples/services/back` (svc-back): serve both, `workerkit serve --dir examples/go-services --dir examples/services/back`. Go cannot define a WorkerEntrypoint class.
