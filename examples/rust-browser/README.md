# rust-browser

Browser Rendering, from a Rust Worker (workers-rs). How to build and deploy: [docs/workers/sdk-rust-worker.md](../../../docs/workers/sdk-rust-worker.md).

## Uses

`[browser]` binding `BROWSER`. The host needs a CDP provider (`BROWSER_CDP_URL`, docs/workers/browser.md).

## Build and run locally

```
sh workers/scripts/build-rust-worker.sh rust-browser      # dist/worker.js + dist/index_bg.wasm
workerkit dev workers/examples/rust-browser
```

Needs rustup's toolchain with the `wasm32-unknown-unknown` target and `cargo install worker-build`. Request it with the header `X-Worker: <name in wrangler.toml>`.

## Try it

```
GET / -> {"product":"Chrome/...","session":"..."}
```

## Notes

No typed API: the binding is a `Fetcher`. The example acquires a session, upgrades to the DevTools WebSocket and asks the browser for its version. Verified here against headless Chrome.
