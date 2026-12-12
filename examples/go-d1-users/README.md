# go-d1-users

A D1 database from Go: exec, prepare, bind, run, all, first, batch (atomic). Same API as [d1-users](../d1-users), in Go with the [`worker`](../../sdk/go/worker) SDK (standard toolchain, standard library only).

## Uses

D1 database `DB`.

## Build and run locally

```
workers/examples/go-d1-users/build.sh        # .dist/go.wasm + .dist/worker.js (Go 1.24+)
workerkit dev workers/examples/go-d1-users
```

Then `POST /users {"name":"ann"} ; GET /users ; POST /batch` with the header `X-Worker: go-d1-users` (or the host name `go-d1-users.localhost`).

## Deploy it

```
workers/examples/go-d1-users/build.sh && DPLY_TOKEN=... workerkit deploy workers/examples/go-d1-users
```

`workerkit deploy` sends the `.wasm` next to `main` as a precompiled module.

## Notes

Needs a SQLD server (`D1_SQLD_URL`, see scripts/try-d1.sh). Compiled and type-checked, not run here (no sqld on the machine it was written on).
