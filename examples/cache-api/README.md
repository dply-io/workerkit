# cache-api

Shows the Cache API: a pretend slow origin is computed once and then served from cache for 60 seconds. Fetch the same key twice to see a miss then a hit (same timestamp, origin counter unchanged), evict it, or switch to a named cache.

## Uses

`caches.default`, `caches.open("mine")`, `ctx.waitUntil`.

## Run it locally

```
workerkit dev workers/examples/cache-api
```

Then open `http://cache-api.localhost:8787` (change the port with `--listen 127.0.0.1:<port>`; the `X-Worker: cache-api` header also works for API calls). Local settings: `wrangler.toml`; nothing else to configure.

## Deploy it

```
DPLY_TOKEN=... workerkit deploy workers/examples/cache-api
```

Or self-host the engine (docs/workers/self-host.md) and deploy there.

## API

```
GET /slow?n=1
-> computed n=1 at 2026-12-12T00:15:35Z   (x-source: origin, x-origin-calls: 1)
```
```
GET /slow?n=1  (again)
-> same text   (x-source: cache)
```
```
GET /named?n=1
-> the same through caches.open("mine")
```
```
DELETE /slow?n=1
-> true
```

## Not covered

The origin counter is per Worker process memory and resets when the Worker sleeps.
