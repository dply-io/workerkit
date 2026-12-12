# send-email

Send mail from a worker. The form calls the worker, which sends through the `send_email` binding either from an object (`simple`: text and html) or as hand-written MIME (`raw`). The host relays through an SMTP server the operator configures.

Open the page at `/` and press the buttons. Every button makes a real request to the worker's API and shows the request and the raw response in the panel at the bottom.

## Uses

- `[[send_email]]` (`EMAIL`) and `EmailMessage` from `cloudflare:email`
- `[assets]`: the page

## Run it locally

```
workerkit dev workers/examples/send-email
```
Open http://send-email.localhost:8787/ . Without a browser, send `X-Worker: send-email` to `http://127.0.0.1:8787/`.

Needs a `workerd` binary: `WORKERD_BIN=/path/to/workerd`, or `workerd` on `PATH`.

**This example needs mail configured.** Without an SMTP server `send()` throws and the page says so. Locally run a mail catcher (Paddock) and start with `SMTP_URL=smtp://127.0.0.1:1025 EMAIL_ALLOW_ANY_FROM=1 workerkit dev workers/examples/send-email`. In production the operator sets `SMTP_URL` and `EMAIL_ALLOWED_FROM_DOMAINS`.

## Deploy it

```
DPLY_TOKEN=<api token> workerkit deploy --example send-email --name my-send-email
```

Or deploy your own copy with `workerkit deploy workers/examples/send-email` (a multi-worker example deploys with `--example`), or self-host the engine: [docs/workers/self-host.md](../../../docs/workers/self-host.md).

## API

| Request | What it does |
|---|---|
| `GET /simple?to=a@b.org&subject=hi&text=hello` | `env.EMAIL.send({from, to, subject, text, html})` |
| `GET /raw?to=a@b.org&subject=hi&text=hello` | the same as a raw MIME `EmailMessage` |

All three query parameters are optional (defaults keep the original `GET /simple`). The sender is fixed at `hello@example.com`. Answer: `{"messageId":"<...@example.com>"}`. A recipient with spaces, commas or line breaks, or a subject with a line break, gets 400.

## Not covered

Attachments (only in raw MIME) and receiving mail. See [docs/workers/email.md](../../../docs/workers/email.md).
