# rust-d1

D1, from a Rust Worker (workers-rs). How to build and deploy: [docs/workers/sdk-rust-worker.md](../../../docs/workers/sdk-rust-worker.md).

## Uses

D1 database `DB`.

## Build and run locally

```
sh workers/scripts/build-rust-worker.sh rust-d1      # dist/worker.js + dist/index_bg.wasm
workerkit dev workers/examples/rust-d1
```

Needs rustup's toolchain with the `wasm32-unknown-unknown` target and `cargo install worker-build`. Request it with the header `X-Worker: <name in wrangler.toml>`.

## Try it

```
POST /users {"name":"ann"}, GET /users, GET /users/<id>, DELETE /users/<id>, POST /batch, GET /fail
```

## Notes

Typed: `env.d1`, `prepare().bind().run()/all()/first()`, `batch`, `exec` (cargo feature `d1`). **Not run end to end here**: D1 needs a libSQL `sqld` server (`D1_SQLD_URL`, docs/workers/d1.md) and none was available; the worker builds, loads and reaches the D1 gateway (which answers `unknown binding` without sqld).
