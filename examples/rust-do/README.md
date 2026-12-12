# rust-do

Durable Objects (a #[durable_object] class), from a Rust Worker (workers-rs). How to build and deploy: [docs/workers/sdk-rust-worker.md](../../../docs/workers/sdk-rust-worker.md).

## Uses

Durable Object binding `COUNTER`, class `Counter` (SQLite).

## Build and run locally

```
sh workers/scripts/build-rust-worker.sh rust-do      # dist/worker.js + dist/index_bg.wasm
workerkit dev workers/examples/rust-do
```

Needs rustup's toolchain with the `wasm32-unknown-unknown` target and `cargo install worker-build`. Request it with the header `X-Worker: <name in wrangler.toml>`.

## Try it

```
GET /hit/a, GET /alarm/a?in=1, GET /state/a, GET /ws/a (WebSocket)
```

## Notes

Typed: `#[durable_object]`, `DurableObject`, `state.storage().sql()`, `set_alarm`, hibernating `accept_web_socket`. The host's wrapper (alarm tracking, migrations) handles the Rust class unchanged. The WebSocket route echoes with a count, verified over a real socket.
