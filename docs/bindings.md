# Workers on dply base

Run a Cloudflare Workers script (ES module + `wrangler.toml`) next to your databases. The worker sleeps when idle and wakes on the next request; its bindings are served by dply base.

Runnable samples: `examples/`, each with a `scripts/try-*.sh`.

## Binding support

Status: **works** (tested against real workerd), **planned**, **stub** (loads, throws "not supported on dply base" when used, so the wrangler config still deploys).

| Binding | wrangler key | Status | Notes | Page |
|---|---|---|---|---|
| fetch handler | `main` | works | the worker's HTTP entry; scale to zero, wake on request | [deploy](#host-http-api) |
| Variables | `vars` | works | strings, numbers, booleans | [env.md](env.md) |
| Secrets | `.dev.vars`, API | works | encrypted at rest, write-only | [env.md](env.md) |
| Version metadata | `version_metadata` | works | `id`, `timestamp` | [env.md](env.md) |
| KV | `kv_namespaces` | works | Valkey | [kv.md](kv.md) |
| R2 | `r2_buckets` | works | any S3 (Spaces) | [r2.md](r2.md) |
| D1 | `d1_databases` | works | libSQL (sqld) | [d1.md](d1.md) |
| Queues | `queues.producers`, `queues.consumers` | works | Valkey sorted set, retries, DLQ | [queues.md](queues.md) |
| Durable Objects | `durable_objects`, `migrations` | works | SQLite, alarms, WebSocket hibernation | [durable-objects.md](durable-objects.md) |
| Cron Triggers | `triggers.crons` | works | wakes the worker each minute it matches | [cron.md](cron.md) |
| Service bindings | `services` | works | fetch, RPC, named entrypoints, props, `ctx.exports` | [service-bindings.md](service-bindings.md) |
| Hyperdrive | `hyperdrive` | works | direct TCP to dply base Postgres/MySQL (no pooling yet) | [hyperdrive.md](hyperdrive.md) |
| Static assets | `assets` | works | served by the host, never wakes the worker; SPA/404-page, `_headers`, `_redirects` | [assets.md](assets.md) |
| Rate limiting | `ratelimits` | works | Valkey fixed window, exact and global | [ratelimit.md](ratelimit.md) |
| Workflows | `workflows` | works | durable steps, sleep, retries, events; replay engine on Valkey | [workflows.md](workflows.md) |
| Cache API | runtime (`caches`) | works | Valkey, per tenant; HIT/MISS, Range, 304 | [cache.md](cache.md) |
| Workers AI | `ai` | works | text generation (streaming) and embeddings on any OpenAI-compatible endpoint | [ai.md](ai.md) |
| Send Email | `send_email` | works | any SMTP server; sender-domain policy and per-tenant daily cap | [email.md](email.md) |
| Browser Rendering | `browser` | works | CDP provider that starts a browser per connection (or one dev Chrome) | [browser.md](browser.md) |
| Analytics Engine | `analytics_engine_datasets` | works | stored in libSQL; SQL read API (SQLite dialect) | [analytics-engine.md](analytics-engine.md) |
| Tail Workers | `tail_consumers` | works | one event per invocation with logs and exceptions | [tail-workers.md](tail-workers.md) |
| Secrets Store | `secrets_store_secrets` | works | org-level encrypted store; read at call time | [secrets-store.md](secrets-store.md) |
| unsafe_eval | `unsafe_eval` | works | workerd's UnsafeEval binding | [worker-loader.md](worker-loader.md) |
| Durable Object facets | `ctx.facets` | works | workerd native; SQLite storage per facet | [durable-objects.md](durable-objects.md#facets) |
| Worker Loader | `worker_loaders` | works | workerd's dynamic loader, per worker | [worker-loader.md](worker-loader.md) |
| Dispatch namespaces | `dispatch_namespaces` | works | `<namespace>--<name>` workers of the same org; fetch and RPC | [dispatch-namespaces.md](dispatch-namespaces.md) |
| Containers, Sandboxes | `containers` | design | pod per container instance after the Kubernetes driver; a declared `[[containers]]` still deploys | [WORKERS.md section 9](../internal/WORKERS.md) |
| Vectorize, Images, Media, Stream, Pipelines, AI Search, mTLS, VPC, legacy blobs | `vectorize`, `images`, `media`, `stream`, `pipelines`, `ai_search`, `mtls_certificates`, `vpc_services`, `blobs` | stub | deploys; throws "not supported on dply base" when used (same as OpenOrange) | [unsupported.md](unsupported.md) |


Try it locally (needs a workerd binary in `WORKERD_BIN`; the scripts find the one in `eval/orange` by themselves):

```
cd workers
sh scripts/coldstart.sh        # examples/kv-counter, cold start timings
sh scripts/try-hyperdrive.sh   # examples/hyperdrive-pg: a worker querying a local dply base database
sh scripts/try-assets.sh        # examples/assets-site: files without waking the worker
sh scripts/try-ratelimit.sh     # examples/ratelimit-api: 3 per minute per key
sh scripts/try-workflows.sh     # examples/workflow-demo: steps, retries, sleep, event
sh scripts/try-cache.sh         # examples/cache-api: caches.default hits, delete, named cache
sh scripts/try-ai.sh            # examples/ai-chat against a fake OpenAI-compatible server
sh scripts/try-email.sh         # examples/send-email through Paddock's mail catcher (127.0.0.1:1025)
sh scripts/try-browser.sh        # examples/browser-shot: a worker drives headless Chrome
sh scripts/try-analytics.sh      # examples/analytics-hits: data points stored, read back with SQL
sh scripts/try-loader.sh         # examples/loader-and-stubs: Worker Loader, unsafe_eval, unsupported stubs
sh scripts/try-secrets-store.sh  # examples/secrets-store
sh scripts/try-tail.sh           # examples/tail: producer logs and throws, consumer's tail() sees it
sh scripts/try-dispatch.sh       # examples/dispatch: a platform worker dispatching to customer workers
sh scripts/try-facets.sh         # examples/do-facets: a facet's storage and an alarm
sh scripts/try-services.sh     # examples/services: fetch, RPC, named entrypoints, props
sh scripts/try-notes.sh        # examples/kv-notes, get/put/list/delete
sh scripts/try-r2.sh           # examples/r2-files against the local SeaweedFS
sh scripts/try-d1.sh           # examples/d1-users against sqld (command in d1.md)
sh scripts/try-do.sh           # examples/do-counter: SQLite objects, alarms across sleep, WebSocket
sh scripts/try-cron.sh         # examples/cron-ticker: waits for the next minute
sh scripts/try-queues.sh       # examples/queue-jobs: batches, retries, dead-letter queue
sh scripts/try-env.sh          # examples/env-secrets: vars, .dev.vars, version metadata
go test ./...                  # VALKEY_ADDR, R2_S3_ENDPOINT, D1_SQLD_URL, WORKERD_BIN add the tests that need them
```

## Actors, workflows and streams

Open-source JavaScript libraries on Durable Objects (`js/`, Apache-2.0, no dependencies). They are not a binding: they run inside your worker. A worker with actors needs one Durable Object binding and one migration, whatever the number of actors.

| Page | What |
|---|---|
| [actors.md](actors.md) | overview and quickstart: from zero to a working actor on local workerd |
| [actors-state.md](actors-state.md) | state, vars, actions, errors, lifecycle hooks |
| [actors-realtime.md](actors-realtime.md) | events, connections, hibernating WebSockets |
| [actors-schedules.md](actors-schedules.md) | `schedule`, `cron`, alarms |
| [actors-sqlite.md](actors-sqlite.md) | `c.db`, `c.sql`, `onMigrate` |
| [actors-queues.md](actors-queues.md) | queues with replies, `onRequest` |
| [actors-workflows.md](actors-workflows.md) | durable workflows: steps, sleep, queue waits, retries, join/race, versioning (not the Cloudflare Workflows binding, which is [workflows.md](workflows.md)) |
| [actors-streams.md](actors-streams.md) | Durable Streams over HTTP: append, read, long-poll, SSE |
| [actors-client.md](actors-client.md) | `createClient`, `getOrCreate`, actions over HTTP, `.connect()`, `.send()` |
| [actors-inspector.md](actors-inspector.md) | state, timers, SQL and workflow history over HTTP |
| [actors-reference.md](actors-reference.md) | limits and error codes |
| [actors-troubleshooting.md](actors-troubleshooting.md) | symptoms and fixes |
| [actors-production.md](actors-production.md) | checklist: auth, secrets, migrations, waking up |
| [actors-architecture.md](actors-architecture.md) | how it works |

Samples: `examples/actors-guide` (every sample in these pages, run by `scripts/actors-guide-check.mjs`), `actors-chat` (a chat room with a browser page), `actors-workflow`. Not available: [unsupported.md](unsupported.md#actors-features-workerkit-does-not-have).

## Host HTTP API

Served by the engine (`workersaas.Start`, enabled by `WORKERS_ROOT`), on the same listener as the database API (`API_ADDR`), so it needs the same `Authorization: Bearer <ENGINE_TOKEN>`. Every route also needs `X-Org: <org id>`, set by the web app: a worker belongs to the org that first deployed its name, and any other org gets `404` (`409` on a deploy over someone else's name). Errors are `{"error": "..."}`.

A worker in the responses:

```json
{"name": "api", "url": "https://api.workers.base.dply.io", "awake": false,
 "version": {"id": "bae32cac0d517fcc", "timestamp": "2026-12-08T22:55:57Z"},
 "bindings": [{"type": "kv", "name": "KV", "resource": "ns"}, {"type": "var", "name": "GREETING"},
              {"type": "secret", "name": "API_KEY"}, {"type": "cron", "name": "*/5 * * * *"}]}
```

Binding `type` is one of `var`, `secret`, `kv`, `r2`, `d1`, `ratelimit`, `workflow`, `ai`, `secrets_store_secret`, `send_email`, `browser`, `analytics_engine`, `assets`, `service`, `hyperdrive`, `queue_producer`, `queue_consumer`, `durable_object`, `version_metadata`, `cron`; `resource` is the namespace id, bucket, database id, queue or class; values of vars and secrets are never returned.

| Route | Body | Answer |
|---|---|---|
| `GET /workers` | | `{"workers": [worker, ...]}` of the org, by name |
| `PUT /workers/{name}` | `{"wrangler": "<wrangler.toml text>", "wrangler_file": "wrangler.toml" or "wrangler.json", "script": "<bundled ES module>", "assets": {"/index.html": "<base64>"}}` (`assets` only with `[assets]`; `script` may be left out then) | `200` worker (deploys or redeploys; the worker is asleep until its first request); `400` bad name, config or cron; `409` name taken |
| `GET /workers/{name}` | | worker |
| `DELETE /workers/{name}` | | `204`; removes code, Durable Object data, alarms and secrets |
| `GET /workers/{name}/bindings` | | `{"bindings": [...]}` |
| `GET /workers/{name}/logs?tail=65536` | | `text/plain`, the last `tail` bytes (up to 1 MiB) of workerd's output, `console.log` included |
| `PUT /workers/{name}/hyperdrive/{binding}` | `{"connection_string": "postgres://user:pw@host:5432/db"}` | `204`; write-only, restarts the worker |
| `DELETE /workers/{name}/hyperdrive/{binding}` | | `204` |
| `POST /analytics/sql` | SQL text or `{"sql": "..."}` | `{"meta", "data", "rows"}`; a read-only SELECT over the org's datasets (see analytics-engine.md); present when sqld is configured |
| `GET/PUT/DELETE /secrets-stores/{store}/secrets[/{name}]` | `{"value": "..."}` on PUT | Secrets Store, see secrets-store.md |
| `GET /workers/{name}/secrets` | | `{"secrets": ["API_KEY"]}` |
| `PUT /workers/{name}/secrets/{KEY}` | `{"value": "..."}` | `204`; restarts the worker |
| `DELETE /workers/{name}/secrets/{KEY}` | | `204` |

Names are `a-z0-9-`, up to 63 characters, global across orgs. Requests to a worker go to the request host (`WORKERS_ADDR`) with `Host: <name>.workers.base.dply.io`; the first one wakes it. Not in the API yet: usage and metrics, per-binding resource management (KV keys, R2 objects, D1 tables), custom domains, deploy history.

## Also

[workerkit vs. running Workers elsewhere](compare.md) | [workerkit dev](dev.md) | [migrate (design)](migrate.md) | [conformance runner](conformance.md) | [Demo gallery](demos.md) (every example, how to run and deploy it) | examples: [hello-actor](example-hello-actor.md), [realtime-cursors](example-realtime-cursors.md), [ai-agent](example-ai-agent.md), [multi-worker](example-multi-worker.md)
