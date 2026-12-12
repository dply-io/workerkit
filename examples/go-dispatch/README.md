# go-dispatch

A platform worker in Go that runs each customer's worker by name through a dispatch namespace. Same API as [dispatch](../dispatch), in Go with the [`worker`](../../sdk/go/worker) SDK (standard toolchain, standard library only).

## Uses

dispatch namespace `DISPATCHER`.

## Build and run locally

```
workers/examples/go-dispatch/build.sh        # .dist/go.wasm + .dist/worker.js (Go 1.24+)
workerkit dev workers/examples/go-dispatch
```

Then `GET /acme/index ; GET /bob/pricing` with the header `X-Worker: go-dispatch` (or the host name `go-dispatch.localhost`).

## Deploy it

```
workers/examples/go-dispatch/build.sh && DPLY_TOKEN=... workerkit deploy workers/examples/go-dispatch
```

`workerkit deploy` sends the `.wasm` next to `main` as a precompiled module.

## Notes

The customers are the JS workers in `examples/dispatch` (customers--acme, customers--bob): `workerkit serve --dir examples/go-dispatch --dir examples/dispatch/acme --dir examples/dispatch/bob`.
