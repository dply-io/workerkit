# kv-counter

A counter that survives restarts. Each request reads a number from a KV namespace, adds one, writes it back and answers with a greeting taken from a plain variable. The page at `/` has a button that counts a request and shows the result.

## Uses

KV namespace `KV`, variable `GREETING`.

## Run it locally

```
workerkit dev workers/examples/kv-counter
```

Then open `http://kv-counter.localhost:8787` (change the port with `--listen 127.0.0.1:<port>`; the `X-Worker: kv-counter` header also works for API calls). Local settings: `wrangler.toml`.

KV is in memory unless `VALKEY_ADDR` points at a Valkey/Redis.

## Deploy it

```
DPLY_TOKEN=... workerkit deploy workers/examples/kv-counter
```

Or self-host the engine (docs/workers/self-host.md) and deploy there.

## API

```
GET /  (Accept: text/plain, or anything but text/html)
-> hi 3
```

## Not covered

No reset endpoint, and KV has no atomic increment: two simultaneous requests can both read the same number. Use a Durable Object (see do-counter) when exactness matters.
