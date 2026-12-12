# rust-cron

Cron Triggers, from a Rust Worker (workers-rs). How to build and deploy: [docs/workers/sdk-rust-worker.md](../../../docs/workers/sdk-rust-worker.md).

## Uses

Cron `* * * * *` and `*/2 * * * *`, KV namespace `TICKS`.

## Build and run locally

```
sh workers/scripts/build-rust-worker.sh rust-cron      # dist/worker.js + dist/index_bg.wasm
workerkit dev workers/examples/rust-cron
```

Needs rustup's toolchain with the `wasm32-unknown-unknown` target and `cargo install worker-build`. Request it with the header `X-Worker: <name in wrangler.toml>`.

## Try it

```
GET / lists the runs; wait for the next minute
```

## Notes

Typed: `#[event(scheduled)]`, `ScheduledEvent`. Verified by waiting for a real tick.
