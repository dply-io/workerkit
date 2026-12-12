# browser-shot

Load a page in a real browser from a worker and take a screenshot. The worker opens a session through the `browser` binding, speaks the Chrome DevTools Protocol over a WebSocket, navigates, reads the title and captures a PNG. The page shows the screenshot.

Open the page at `/` and press the buttons. Every button makes a real request to the worker's API and shows the request and the raw response in the panel at the bottom.

## Uses

- `[browser]` (`BROWSER`)
- `[assets]` with `run_worker_first = true`: a browser gets the page at `/`, any other client gets the API

## Run it locally

```
workerkit dev workers/examples/browser-shot
```
Open http://browser-shot.localhost:8787/ . Without a browser, send `X-Worker: browser-shot` to `http://127.0.0.1:8787/`.

Needs a `workerd` binary: `WORKERD_BIN=/path/to/workerd`, or `workerd` on `PATH`.

**This example needs a browser configured.** Without one the call fails and the page says so. For development start Chrome with `--headless=new --remote-debugging-port=9222`, then run the host with `BROWSER_CDP_URL=http://127.0.0.1:9222 BROWSER_ALLOW_SHARED=1` (one shared Chrome, development only). In production set `BROWSER_WS_URL` to a provider that starts a fresh browser per connection.

## Deploy it

```
DPLY_TOKEN=<api token> workerkit deploy --example browser-shot --name my-browser-shot
```

Or deploy your own copy with `workerkit deploy workers/examples/browser-shot` (a multi-worker example deploys with `--example`), or self-host the engine: [docs/workers/self-host.md](../../../docs/workers/self-host.md).

## API

| Request | Answer |
|---|---|
| `GET /` | the built-in test page: `{"title":"dply base browser","screenshotPngBytes":7625,"pngMagic":"PNG"}` |
| `GET /?url=https://example.com` | the same for that page (http and https only; anything else is 400) |
| `GET /?url=...&image=1` | adds `"png"`, the screenshot as base64 |

## Not covered

Only the binding's `/v1` calls; the worker drives CDP by hand (real apps use `@cloudflare/puppeteer`). See [docs/workers/browser.md](../../../docs/workers/browser.md).
