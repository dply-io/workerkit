# rust-ratelimit

Rate limiting, from a Rust Worker (workers-rs). How to build and deploy: [docs/workers/sdk-rust-worker.md](../../../docs/workers/sdk-rust-worker.md).

## Uses

Rate limit binding `LIMITER` (3 per 60 s).

## Build and run locally

```
sh workers/scripts/build-rust-worker.sh rust-ratelimit      # dist/worker.js + dist/index_bg.wasm
workerkit dev workers/examples/rust-ratelimit
```

Needs rustup's toolchain with the `wasm32-unknown-unknown` target and `cargo install worker-build`. Request it with the header `X-Worker: <name in wrangler.toml>`.

## Try it

```
GET /?key=ann four times: 200, 200, 200, 429
```

## Notes

Typed: `env.rate_limiter`, `limit`.
