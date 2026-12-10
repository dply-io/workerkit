# Secrets Store

```toml
[[secrets_store_secrets]]
binding = "STRIPE_KEY"
store_id = "prod"
secret_name = "stripe_key"
```

`await env.STRIPE_KEY.get()` returns the secret's value (a string). A store belongs to an org and is shared by all of its workers, so one rotation reaches every worker. The value is read at call time: changing it takes effect on the next `get()` without restarting anything. A missing secret throws "secret not found in the store". Values are encrypted at rest (AES-256-GCM, `WORKERS_SECRET_KEY`) and never listed.

Engine API (same auth and `X-Org` as the rest of the host API):

| Route | Body | Answer |
|---|---|---|
| `GET /secrets-stores/{store}/secrets` | | `{"secrets": ["stripe_key"]}` (names only) |
| `PUT /secrets-stores/{store}/secrets/{name}` | `{"value": "..."}` | `204` |
| `DELETE /secrets-stores/{store}/secrets/{name}` | | `204` |

Locally, `workerkit` fills the stores from `.dev.vars` lines named `SECRETS_STORE__<store_id>__<secret_name>=value`.

Differences: one store id is just a namespace here (no store creation step, no per-secret scopes or roles, no audit log); the binding has only `get()`.

Sample: `examples/secrets-store`, `sh scripts/try-secrets-store.sh`. Tests: `go test ./host` (isolation between orgs and stores, not stored in clear text).
