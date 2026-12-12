# rust-hyperdrive

Hyperdrive, from a Rust Worker (workers-rs). How to build and deploy: [docs/workers/sdk-rust-worker.md](../../../docs/workers/sdk-rust-worker.md).

## Uses

Hyperdrive binding `DB`. Locally `CLOUDFLARE_HYPERDRIVE_LOCAL_CONNECTION_STRING_DB` (or `localConnectionString`).

## Build and run locally

```
sh workers/scripts/build-rust-worker.sh rust-hyperdrive      # dist/worker.js + dist/index_bg.wasm
workerkit dev workers/examples/rust-hyperdrive
```

Needs rustup's toolchain with the `wasm32-unknown-unknown` target and `cargo install worker-build`. Request it with the header `X-Worker: <name in wrangler.toml>`.

## Try it

```
GET / -> server version and the binding's host, port, user and database (never the password)
```

## Notes

Typed: `env.hyperdrive`, `connect()` (a TCP socket), `host()`, `port()`, ... The example speaks the Postgres wire protocol by hand (trust auth only) to stay dependency-light; a real app uses a driver that runs on a socket.
