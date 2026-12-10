# workerkit compatibility

What `workerkit serve` (engine: workerd) runs. "Tested" means
a test or a `scripts/try-*.sh` run against real workerd, with the example named; the
status column follows the binding table in [bindings.md](bindings.md) and the "Workers bindings" rows
Nothing here is claimed from Cloudflare's docs alone.

## Running it

```
workerkit serve TARGET [--listen 127.0.0.1:8787] [--state DIR] [--wall-ms N] [--memory-mb N]
```

`TARGET` is a project directory, a `wrangler.toml`/`.json`/`.jsonc` file, or a folder of projects
(each immediate subfolder with a wrangler file). Every app answers at `NAME.localhost:<port>`,
NAME being the wrangler `name` (also `X-Worker: NAME` for clients without `*.localhost`).
`routes` in a wrangler file are not read: every app is reached by name. State (apps, Durable
Object data, `admin.sock`, `admin.token`) lives in `--state`, else `$WORKERKIT_STATE`, else
`~/.local/state/workerkit`; it must be a short path (unix socket limit). Apps in the state dir
that are no longer in TARGET are removed at start.

Operator commands talk to the running server over `<state>/admin.sock` (0600) with the bearer
token in `<state>/admin.token`: `workerkit status | list | logs APP [--n BYTES] | tail APP`.
`GET /ready` on the socket answers 200 once the server is listening; the other routes need the token.

## Per-app limits

| Flag | Enforced? | How |
|---|---|---|
| `--wall-ms N` | yes | the host cancels a request after N ms and answers 504. WebSocket upgrades are exempt. The worker keeps running whatever it was doing for that request. |
| `--memory-mb N` | partly | the host reads the workerd process's resident size every second and kills the app when it is over N MB. A spike can overshoot; the request in flight fails with 502 and the next one wakes the app fresh. |
| `--cpu-ms N` | **no** | workerd has no per-request CPU limit in this setup. The flag only prints a warning. |

## Bindings

Backends without configuration are in memory and lose data when workerkit stops; set the variables to persist.

| Binding | Status | Notes |
|---|---|---|
| fetch handler, `vars`, `.dev.vars`, version metadata | tested | examples `kv-counter`, `env-secrets` |
| Static assets (`assets`, SPA / 404-page, `_headers`, `_redirects`) | tested | `assets-site`; served by the host without waking the worker |
| KV | tested | memory, or Valkey with `VALKEY_ADDR` |
| Cache API | tested | memory, or Valkey |
| Rate limiting | tested | memory, or Valkey |
| Queues (producers, consumers, retries, DLQ) | tested | `queue-jobs`; memory, or Valkey |
| Workflows | tested | `workflow-demo`; memory, or Valkey |
| Durable Objects (SQLite, alarms, WebSocket hibernation, facets) | tested | `do-counter`, `do-facets`; on disk in the state dir |
| Cron Triggers | tested | `cron-ticker`; checked each minute, wakes the app |
| Service bindings (fetch, RPC, entrypoints, props, `ctx.exports`) | tested | `services` |
| Tail Workers | tested | `tail` |
| Dispatch namespaces | tested | `dispatch` |
| Secrets Store | tested | `secrets-store`; `.dev.vars` entries `SECRETS_STORE__<store>__<name>` |
| Worker Loader, `unsafe_eval` | tested | `loader-and-stubs` |
| R2 | tested, needs a backend | `R2_S3_ENDPOINT` (any S3); not available without it |
| D1 | tested, needs a backend | `D1_SQLD_URL` (libSQL sqld); not available without it |
| Analytics Engine | tested, needs a backend | sqld, as D1; SQL read API at `/_dev/analytics/sql` |
| Hyperdrive | tested, needs a database | `CLOUDFLARE_HYPERDRIVE_LOCAL_CONNECTION_STRING_<BINDING>`; direct TCP, no pooling |
| Workers AI | partial | text generation and embeddings against an OpenAI-compatible endpoint (`AI_BASE_URL`, `AI_API_KEY`, `AI_MODEL_MAP`); not Cloudflare's model catalogue |
| Send Email | partial | through an SMTP server (`SMTP_URL`) |
| Browser Rendering | partial | a CDP provider (`BROWSER_CDP_URL` or per-connection) rather than Cloudflare's |
| Containers, Sandboxes | not supported | a `[[containers]]` block still loads; no container runs |
| Vectorize, Images, Media Transformations, Stream, Pipelines, AI Search, mTLS certificates, VPC services, legacy blobs | not supported | the config loads; using the binding throws "not supported" ([unsupported.md](unsupported.md)) |
| `routes`, custom domains, TLS | not supported | apps are reached at `NAME.localhost` |
| per-request CPU limits, Cloudflare account features (dashboard, analytics UI, versions/gradual deploys) | not supported | |
