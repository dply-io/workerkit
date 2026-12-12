# cron-ticker

A Cron Trigger. The host wakes the worker every minute and every second minute and runs `scheduled()`, which records the tick in KV. The page lists the ticks and counts down to the next ones.

Open the page at `/` and press the buttons. Every button makes a real request to the worker's API and shows the request and the raw response in the panel at the bottom.

## Uses

- `[triggers] crons` with two expressions (`* * * * *`, `*/2 * * * *`)
- `[[kv_namespaces]]` (`TICKS`)
- `[assets]` with `run_worker_first = true`: the page is served only to a browser (`Accept: text/html`), so `GET /` still answers the API for any other client

## Run it locally

```
workerkit dev workers/examples/cron-ticker
```
Open http://cron-ticker.localhost:8787/ . Without a browser, send `X-Worker: cron-ticker` to `http://127.0.0.1:8787/`.

Needs a `workerd` binary: `WORKERD_BIN=/path/to/workerd`, or `workerd` on `PATH`.

## Deploy it

```
DPLY_TOKEN=<api token> workerkit deploy --example cron-ticker --name my-cron-ticker
```

Or deploy your own copy with `workerkit deploy workers/examples/cron-ticker` (a multi-worker example deploys with `--example`), or self-host the engine: [docs/workers/self-host.md](../../../docs/workers/self-host.md).

## API

| Request | What it does |
|---|---|
| `GET /` (not from a browser navigation) | the recorded ticks, `"<cron>@<ISO time>"` |

```
GET /
-> ["* * * * *@2026-12-11T17:14:00.000Z","*/2 * * * *@2026-12-11T17:14:00.000Z"]
```

## Not covered

There is no HTTP endpoint to fire a schedule by hand: the host runs them, so the first tick appears at the next minute boundary. A minute the host was down is not made up. See [docs/workers/cron.md](../../../docs/workers/cron.md).
