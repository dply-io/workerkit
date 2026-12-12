# rust-email

Send Email, from a Rust Worker (workers-rs). How to build and deploy: [docs/workers/sdk-rust-worker.md](../../../docs/workers/sdk-rust-worker.md).

## Uses

`[[send_email]]` binding `EMAIL`. The host needs `SMTP_URL` and `EMAIL_ALLOWED_FROM_DOMAINS=example.com` (docs/workers/email.md).

## Build and run locally

```
sh workers/scripts/build-rust-worker.sh rust-email      # dist/worker.js + dist/index_bg.wasm
workerkit dev workers/examples/rust-email
```

Needs rustup's toolchain with the `wasm32-unknown-unknown` target and `cargo install worker-build`. Request it with the header `X-Worker: <name in wrangler.toml>`.

## Try it

```
GET /simple, GET /raw (optional ?to=&subject=&text=)
```

## Notes

Typed: `env.send_email`, `SendEmailBuilder`, `EmailMessage`. Verified here against a local SMTP sink. Receiving mail (`email()` handler) is not invoked by dply base.
