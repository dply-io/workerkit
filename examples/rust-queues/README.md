# rust-queues

Queues, producer and consumer, from a Rust Worker (workers-rs). How to build and deploy: [docs/workers/sdk-rust-worker.md](../../../docs/workers/sdk-rust-worker.md).

## Uses

Queue producer `JOBS`, consumers on `jobs` and `dead`, KV namespace `LOG`.

## Build and run locally

```
sh workers/scripts/build-rust-worker.sh rust-queues      # dist/worker.js + dist/index_bg.wasm
workerkit dev workers/examples/rust-queues
```

Needs rustup's toolchain with the `wasm32-unknown-unknown` target and `cargo install worker-build`. Request it with the header `X-Worker: <name in wrangler.toml>`.

## Try it

```
POST /send {"n":1} or {"n":2,"fail":true}, POST /batch, GET /log
```

## Notes

Typed: `env.queue`, `send`, `send_batch`, `#[event(queue)]` with `MessageBatch<T>`, `ack`/`retry` (cargo feature `queue`).
