# go-hyperdrive-pg

Hyperdrive from Go: the binding's connection details (never the password). Same API as [hyperdrive-pg](../hyperdrive-pg), in Go with the [`worker`](../../sdk/go/worker) SDK (standard toolchain, standard library only).

## Uses

Hyperdrive `DB`.

## Build and run locally

```
workers/examples/go-hyperdrive-pg/build.sh        # .dist/go.wasm + .dist/worker.js (Go 1.24+)
workerkit dev workers/examples/go-hyperdrive-pg
```

Then `GET /` with the header `X-Worker: go-hyperdrive-pg` (or the host name `go-hyperdrive-pg.localhost`).

## Deploy it

```
workers/examples/go-hyperdrive-pg/build.sh && DPLY_TOKEN=... workerkit deploy workers/examples/go-hyperdrive-pg
```

`workerkit deploy` sends the `.wasm` next to `main` as a precompiled module.

## Notes

Partial: Go gets the connection string and fields but cannot connect, because the standard library has no Postgres client and a driver would need Go's net.Conn over the Worker's `connect()` sockets. `/notes` answers 501. Local: `CLOUDFLARE_HYPERDRIVE_LOCAL_CONNECTION_STRING_DB`.
