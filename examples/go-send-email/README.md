# go-send-email

Sending mail from Go: the simple form and a hand-written MIME message. Same API as [send-email](../send-email), in Go with the [`worker`](../../sdk/go/worker) SDK (standard toolchain, standard library only).

## Uses

`send_email` binding `EMAIL`.

## Build and run locally

```
workers/examples/go-send-email/build.sh        # .dist/go.wasm + .dist/worker.js (Go 1.24+)
workerkit dev workers/examples/go-send-email
```

Then `GET /simple?to=a@b.co ; GET /raw?to=a@b.co` with the header `X-Worker: go-send-email` (or the host name `go-send-email.localhost`).

## Deploy it

```
workers/examples/go-send-email/build.sh && DPLY_TOKEN=... workerkit deploy workers/examples/go-send-email
```

`workerkit deploy` sends the `.wasm` next to `main` as a precompiled module.

## Notes

The raw form builds an `EmailMessage` in `glue/email.js` (Go cannot import `cloudflare:email`). Needs `SMTP_URL` locally.
