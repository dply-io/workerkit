# rust-analytics

Analytics Engine, from a Rust Worker (workers-rs). How to build and deploy: [docs/workers/sdk-rust-worker.md](../../../docs/workers/sdk-rust-worker.md).

## Uses

Analytics Engine dataset `HITS`.

## Build and run locally

```
sh workers/scripts/build-rust-worker.sh rust-analytics      # dist/worker.js + dist/index_bg.wasm
workerkit dev workers/examples/rust-analytics
```

Needs rustup's toolchain with the `wasm32-unknown-unknown` target and `cargo install worker-build`. Request it with the header `X-Worker: <name in wrangler.toml>`.

## Try it

```
GET /page/home
```

## Notes

Typed: `env.analytics_engine`, `AnalyticsEngineDataPointBuilder`. `write_data_point` does not wait.
