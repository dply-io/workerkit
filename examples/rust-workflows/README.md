# rust-workflows

Workflows, from a Rust Worker (workers-rs). How to build and deploy: [docs/workers/sdk-rust-worker.md](../../../docs/workers/sdk-rust-worker.md).

## Uses

Workflow `order-flow` (binding `ORDER`, class `OrderFlow`).

## Build and run locally

```
sh workers/scripts/build-rust-worker.sh rust-workflows      # dist/worker.js + dist/index_bg.wasm
workerkit dev workers/examples/rust-workflows
```

Needs rustup's toolchain with the `wasm32-unknown-unknown` target and `cargo install worker-build`. Request it with the header `X-Worker: <name in wrangler.toml>`.

## Try it

```
GET /start -> {"id":...}; GET /status?id=... -> {"status":"complete","output":{"total":11,"result":"shipped"}}
```

## Notes

workers-rs has no Workflows API. The `OrderFlow` class is a `#[wasm_bindgen]` struct whose `run(event, step)` workerd calls like a `WorkflowEntrypoint`, and the binding is driven through js-sys. `step.do` and `step.sleep` work; retries, `waitForEvent` and `NonRetryableError` were not tried.
