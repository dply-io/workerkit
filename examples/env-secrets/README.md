# env-secrets

Shows what a Worker can read from its environment. Variables are plain text and shown. The secret `API_KEY` is only reported by length, which proves the Worker can read it without ever returning it. Version metadata says which deploy answered.

## Uses

`[vars]`, a secret from `.dev.vars`, `[version_metadata]`.

## Run it locally

```
workerkit dev workers/examples/env-secrets
```

Then open `http://env-secrets.localhost:8787` (change the port with `--listen 127.0.0.1:<port>`; the `X-Worker: env-secrets` header also works for API calls). Local settings: `wrangler.toml`.

Locally a `.dev.vars` file next to wrangler.toml (`KEY=value`); deployed, `PUT /workers/<name>/secrets/<KEY>`.

## Deploy it

```
DPLY_TOKEN=... workerkit deploy workers/examples/env-secrets
```

Or self-host the engine (docs/workers/self-host.md) and deploy there.

## API

```
GET /  (Accept: application/json)
-> {"greeting":"hello","features":["a","b"],"apiKeyLength":17,"version":{"id":"9586...","tag":"","timestamp":"..."}}
```

## Not covered

Secrets are write-only: there is deliberately no way to read one back. `.dev.vars` holds demo values only.
