# Rust Workers (workers-rs) on workerkit

A Rust Worker is the [`worker`](https://crates.io/crates/worker) crate (workers-rs) compiled to `wasm32-unknown-unknown` and bundled by `worker-build` into one JavaScript module plus one `.wasm`. workerkit runs it in workerd like any other Worker: `workerkit serve`, `workerkit dev` and `workerkit deploy` load the precompiled `.wasm` next to the entry script, and every binding workers-rs can reach works. This page is how to build, run and deploy one. The actors client for Rust is a different thing: [Rust SDK](sdk-rust.md).

The examples are `examples/rust-*`. All of them were run here against workerd 1.20261203.1 with a real request; the table below says what each one proves and where workers-rs has no typed API.

## Prerequisites

```
rustup target add wasm32-unknown-unknown
cargo install worker-build            # 0.9; it also downloads wasm-opt and esbuild on first use
```

Use rustup's toolchain (`~/.cargo/bin` first on `PATH`). A Homebrew `rustc` has no `wasm32-unknown-unknown` standard library and `worker-build` will fail. The crate depends on `worker = "0.9"`: `worker-build` 0.9 refuses an older `worker`. Turn on the `queue` feature for `#[event(queue)]` and `d1` for D1.

## A worker

`Cargo.toml`:

```toml
[package]
name = "rust-kv"
version = "0.1.0"
edition = "2021"

[lib]
crate-type = ["cdylib"]

[dependencies]
worker = { version = "0.9", features = ["queue", "d1"] }

[profile.release]
opt-level = "s"
lto = true
codegen-units = 1

[workspace]            # keeps cargo from looking for a parent workspace
```

`src/lib.rs`:

```rust
use worker::*;

#[event(fetch)]
async fn fetch(_req: Request, env: Env, _ctx: Context) -> Result<Response> {
    let kv = env.kv("KV")?;
    let n: u64 = kv.get("hits").text().await?.and_then(|s| s.parse().ok()).unwrap_or(0) + 1;
    kv.put("hits", n.to_string())?.execute().await?;
    Response::ok(format!("{} {} (from Rust)\n", env.var("GREETING")?, n))
}
```

`wrangler.toml` is the same file as for a JavaScript worker, with `main` pointing at the build output:

```toml
name = "rust-kv"
main = "dist/worker.js"
compatibility_date = "2025-01-01"

[vars]
GREETING = "hi"

[[kv_namespaces]]
binding = "KV"
id = "kv1"
```

## Build

`worker-build --release` writes `build/index.js` (wasm-bindgen glue, bundled with esbuild, importing `./index_bg.wasm`) and `build/index_bg.wasm`. workerkit takes one script and the `*.wasm` beside it, so copy both next to each other. `scripts/build-rust-worker.sh <example>` does that:

```
sh scripts/build-rust-worker.sh rust-kv      # dist/worker.js + dist/index_bg.wasm
```

It keeps cargo's target directory in `workers/target-wasm` (the Go build embeds `workers/examples`, so nothing big may live there). `dist/`, `build/` and `Cargo.lock` of the examples are not committed.

## Run

```
workerkit dev examples/rust-kv
wget -qO- --header 'X-Worker: rust-kv' http://127.0.0.1:8787/        # hi 1 (from Rust)
```

`dev` polls `main`, so rebuilding redeploys. The host hands workerd the wasm as a precompiled module, because workerd will not compile WebAssembly from bytes at runtime. Several workers go in one folder, or are passed as `--dir` repeated; the service, tail and dispatch examples run that way. The conformance script builds and runs every `rust-*` example (`node scripts/conformance.mjs`; the Rust cases are skipped when `worker-build` or the target is missing).

## Deploy

```
workerkit deploy examples/rust-kv
```

sends the script and every `*.wasm` next to `main` (`modules` in the deploy request). `--example` cannot deploy these, because the built-in examples are embedded in the binary and wasm is never committed. A hosted Kubernetes deploy keeps worker files in one Secret, which is capped near 900 KiB: the wasm of these examples is 156 to 453 KB (about 25 KB of JavaScript beside it), so most fit, but a Worker that pulls in more crates may not. Check the size of `dist/index_bg.wasm`.

## Bindings

"Typed" means workers-rs has an API for it. "js-sys" means the example drives the binding through `js_sys::Reflect` and `Function::call`, which always works because every binding is an ordinary JavaScript object. Source and request for each is in the example's README.

| Binding | Example | Result | How |
|---|---|---|---|
| KV | `rust-kv` | works | typed |
| R2 | `rust-r2` | works (against MinIO as the S3 backend) | typed; multipart upload has typed calls but was not run |
| D1 | `rust-d1` | builds, loads, reaches the D1 gateway; **not run end to end** (needs a `sqld` server and none was available here) | typed (`d1` feature) |
| Queues, producer and consumer | `rust-queues` | works: send, batch, retry, dead-letter queue | typed (`queue` feature) |
| Cache API | `rust-cache` | works: miss, hit, delete, named cache | typed |
| Service bindings | `rust-services-back`, `rust-services-front` | works: fetch, RPC, an error thrown across | `fetch` typed; RPC methods are `#[wasm_bindgen]` functions on the callee and js-sys calls on the caller. No named entrypoints, no props |
| Durable Objects | `rust-do` | works: a `#[durable_object]` class with SQLite, an alarm and a hibernating WebSocket | typed. The host's wrapper (alarm tracking, migrations) handles the Rust class unchanged |
| Workers AI | `rust-ai` | works (chat and embeddings through a stand-in model server) | typed |
| Analytics Engine | `rust-analytics` | works (write accepted) | typed |
| Rate limiting | `rust-ratelimit` | works: 200, 200, 200, 429 | typed |
| Secrets Store | `rust-secrets-store` | works | typed |
| Hyperdrive | `rust-hyperdrive` | works: a raw Postgres conversation over `Hyperdrive::connect()` | typed binding, hand-written wire protocol (trust auth only) |
| Send Email | `rust-email` | works (a local SMTP sink received both a structured and a raw message) | typed |
| Workflows | `rust-workflows` | works for `step.do` and `step.sleep`; retries and `waitForEvent` not tried | js-sys: no typed API. The workflow class is a `#[wasm_bindgen]` struct whose `run(event, step)` workerd calls |
| Browser Rendering | `rust-browser` | works against headless Chrome: session, DevTools WebSocket, `Browser.getVersion` | typed `Fetcher` and `WebSocket`; CDP by hand |
| Static assets | `rust-assets` | works | typed |
| Variables, secrets | `rust-env-secrets` | works | typed |
| Version metadata | `rust-env-secrets` | works | typed |
| Cron Triggers | `rust-cron` | works: woken at a real minute boundary | typed (`#[event(scheduled)]`) |
| Worker Loader | `rust-loader` | works | js-sys |
| Dispatch namespaces | `rust-dispatch` | works | typed |
| Tail Workers | `rust-tail-producer` | producer works (events reach a JavaScript consumer); **a Rust consumer is not possible** | workers-rs has no `#[event(tail)]` |
| Durable Object facets | none | **not supported in workers-rs**: facets need `ctx.facets` and a class reference; there is no typed API and none was tried through js-sys | |
| Actors (`@workerkit/actors`) | none | the actor class is JavaScript; Rust is a client only ([Rust SDK](sdk-rust.md)) | |

Two things need no binding: RPC methods (any `#[wasm_bindgen] pub fn` becomes a method of the generated WorkerEntrypoint, so a Rust worker can be the callee of a service binding) and `ctx.wait_until` (typed).

## Things to know

- **Class-name checks.** workers-rs refuses a binding whose JavaScript class name is not the one it expects (`Binding cannot be cast to the type Ratelimit from Object`). workerkit builds rate limit, secrets store, service, dispatch and AI bindings in JavaScript, so it gives them the real class names (`Ratelimit`, `Fetcher`, `DynamicDispatcher`, `Ai`). A binding without a typed wrapper can always be cast without the check: `js_sys::Reflect::get(&env, &"NAME".into())?.unchecked_into::<Fetcher>()`.
- **No extra build hooks.** `worker-build` finds handlers by scanning the wasm-bindgen output: `#[event(fetch|queue|scheduled|email)]` and any `#[wasm_bindgen]` export become methods of the entry class. `#[event(tail)]` does not exist.
- **Start time.** A worker's wasm is loaded when it wakes. Measured on an M-series Mac with workerd 1.20261203.1 (a shared, busy machine, so treat as rough): the first request after a cold start answers in 50 to 140 ms (`woke in` 30 to 100 ms in the host log), the JavaScript `kv-counter` in the same range; warm requests take 2 to 6 ms for both.
- **First build.** The first `cargo` build of the `worker` crate takes about 30 seconds; later examples reuse the shared target directory. `worker-build` downloads `wasm-opt` and `esbuild` itself on first use.

## Sizes

Release builds with `opt-level = "s"` and LTO, `index_bg.wasm` (gzipped is about 30 to 35 percent):

| Example | wasm | worker.js |
|---|---|---|
| `rust-services-back` (smallest) | 156 KB | 21 KB |
| `rust-env-secrets` | 174 KB | 22 KB |
| `rust-kv` | 228 KB | 25 KB |
| `rust-queues` | 266 KB | 25 KB |
| `rust-r2` | 412 KB | 25 KB |
| `rust-do` (largest) | 453 KB | 27 KB |

For comparison, the Go worker `go-kv` is a 3.5 MB wasm.
