# ratelimit-api

A rate limit: 3 requests per key in each 60 second window. The worker asks the `ratelimit` binding about a key and answers 200 or 429. The page fires 20 requests and shows a tile per answer.

Open the page at `/` and press the buttons. Every button makes a real request to the worker's API and shows the request and the raw response in the panel at the bottom.

## Uses

- `[[ratelimits]]` (`LIMITER`, `simple = { limit = 3, period = 60 }`)
- `[assets]` with `run_worker_first = true`: a browser gets the page at `/`, any other client gets the API

## Run it locally

```
workerkit dev workers/examples/ratelimit-api
```
Open http://ratelimit-api.localhost:8787/ . Without a browser, send `X-Worker: ratelimit-api` to `http://127.0.0.1:8787/`.

Needs a `workerd` binary: `WORKERD_BIN=/path/to/workerd`, or `workerd` on `PATH`.

## Deploy it

```
DPLY_TOKEN=<api token> workerkit deploy --example ratelimit-api --name my-ratelimit-api
```

Or deploy your own copy with `workerkit deploy workers/examples/ratelimit-api` (a multi-worker example deploys with `--example`), or self-host the engine: [docs/workers/self-host.md](../../../docs/workers/self-host.md).

## API

| Request | Answer |
|---|---|
| `GET /?key=alice` | `200 ok for alice`, then `429 rate limited: alice` from the fourth request in the window |

Without `?key` the key is the client IP. A different key has its own allowance.

## Not covered

Per-route or per-plan limits; see [docs/workers/ratelimit.md](../../../docs/workers/ratelimit.md).
