# rust-cache

Cache API, from a Rust Worker (workers-rs). How to build and deploy: [docs/workers/sdk-rust-worker.md](../../../docs/workers/sdk-rust-worker.md).

## Uses

None (the Cache API is a global).

## Build and run locally

```
sh workers/scripts/build-rust-worker.sh rust-cache      # dist/worker.js + dist/index_bg.wasm
workerkit dev workers/examples/rust-cache
```

Needs rustup's toolchain with the `wasm32-unknown-unknown` target and `cargo install worker-build`. Request it with the header `X-Worker: <name in wrangler.toml>`.

## Try it

```
GET /slow?n=1 (x-source: origin, then cache), GET /named?n=1, DELETE /slow?n=1
```

## Notes

Typed: `Cache::default()`, `Cache::open`, `get`, `put`, `delete`; `ctx.wait_until`.
