# rust-kv

KV, from a Rust Worker (workers-rs). How to build and deploy: [docs/workers/sdk-rust-worker.md](../../../docs/workers/sdk-rust-worker.md).

## Uses

KV namespace `KV`, variable `GREETING`.

## Build and run locally

```
sh workers/scripts/build-rust-worker.sh rust-kv      # dist/worker.js + dist/index_bg.wasm
workerkit dev workers/examples/rust-kv
```

Needs rustup's toolchain with the `wasm32-unknown-unknown` target and `cargo install worker-build`. Request it with the header `X-Worker: <name in wrangler.toml>`.

## Try it

```
GET /  -> hi 3 (from Rust)
GET /keys
```

## Notes

Typed API: `env.kv`, `get().text()`, `put().execute()`, `list()`.
