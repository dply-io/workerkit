# secrets-store

Reads a secret from an organisation-level Secrets Store at call time. The Worker never returns it: only its length and the first 8 hex characters of its SHA-256 hash, so you can check you hold the same value without anyone printing it.

## Uses

Secrets Store binding `STRIPE_KEY` (store `prod`, secret `stripe_key`).

## Run it locally

```
workerkit dev workers/examples/secrets-store
```

Then open `http://secrets-store.localhost:8787` (change the port with `--listen 127.0.0.1:<port>`; the `X-Worker: secrets-store` header also works for API calls). Local settings: `wrangler.toml`.

Locally add `SECRETS_STORE__prod__stripe_key=...` to `.dev.vars`; deployed, `PUT /secrets-stores/prod/secrets/stripe_key` with `{"value":"..."}`.

## Deploy it

```
DPLY_TOKEN=... workerkit deploy workers/examples/secrets-store
```

Or self-host the engine (docs/workers/self-host.md) and deploy there.

## API

```
GET /  (Accept: application/json)
-> {"binding":"STRIPE_KEY","length":20,"hash_prefix":"7967253b"}
```

## Not covered

The earlier version also returned the first 3 characters of the value; that was replaced by the hash fingerprint. Rotating the secret in the store takes effect on the next request.
