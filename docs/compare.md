# workerkit vs. running Workers elsewhere

Other Workers-compatible runtimes exist (self-hosted engines that run workerd and keep Durable Object data in local files). This page lists what they typically ship, what workerkit has for each item, and what is missing. Status: **exists**, **partial**, **missing**.

## CLI

| Typical feature | workerkit | Status |
|---|---|---|
| `dev`: run the project in the current directory on localhost:8787, state in a local directory | `workerkit dev` ([dev.md](dev.md)): watches and reloads, state in `./.workerkit` | exists |
| Run a folder of workers together | `workerkit serve DIR` (every subfolder with a wrangler config) | exists |
| `login` / `link` / `deploy` to a hosted account | `workerkit deploy` with `DPLY_TOKEN`; no interactive `login` or `link` | partial |
| `deploy --dry-run --outdir out`, then `docker build` | Self-host images and Compose/Kubernetes/VM guides ([self-host.md](self-host.md)); no `--dry-run --outdir` | partial |
| `migrate`: move Durable Object data off Cloudflare | Design note only ([migrate.md](migrate.md)) | missing |
| A conformance suite against Cloudflare | `node scripts/conformance.mjs` runs every example's check locally ([conformance.md](conformance.md)); it does not compare against Cloudflare | partial |

## Platform

| Typical feature | workerkit | Status |
|---|---|---|
| Durable Objects with SQLite, alarms, WebSocket hibernation | [durable-objects.md](durable-objects.md) | exists |
| Durable Object or Workflow class in another worker (`script_name`) | refused or unsupported ([durable-objects.md](durable-objects.md), [workflows.md](workflows.md)) | missing |
| Service bindings: fetch, RPC, named entrypoints, props | [service-bindings.md](service-bindings.md) | exists |
| Queues shared by two workers (one produces, one consumes) | [queues.md](queues.md), example `multi-worker` | exists |
| Workflows | [workflows.md](workflows.md), example `multi-worker` | exists |
| Dispatch namespaces | [dispatch-namespaces.md](dispatch-namespaces.md) | exists |
| R2, KV, D1, Hyperdrive, Cache, rate limits, Analytics Engine, email, browser | one page each in [bindings.md](bindings.md) | exists (R2, D1 need an S3 endpoint and a SQLD server) |
| Workers AI on any OpenAI-compatible provider: chat, streaming, tool calling | [ai.md](ai.md); tool calls pass through (example `ai-agent`) | exists |
| Sandbox SDK / Containers | [COMPATIBILITY.md](COMPATIBILITY.md): a `[[containers]]` block loads, no container runs | missing |
| Actors, workflows and streams libraries in JS | `js/` (plain ESM, no build step) | exists (beyond) |
| A JS client for actors, with WebSocket events | `js/actors/client.js` | exists (beyond) |

## Examples

| Typical example | workerkit | Status |
|---|---|---|
| Hello Durable Object (SQLite, RPC) | [example-hello-actor.md](example-hello-actor.md); also `do-counter` | exists |
| Multi-worker: service bindings, RPC, shared queue, Workflow | [example-multi-worker.md](example-multi-worker.md) (plus `services`, `dispatch`) | exists |
| Dispatch namespace | `dispatch` | exists |
| R2 file service | `r2-files` | exists |
| Workers AI chat, streaming, tool calling | `ai-chat`, [example-ai-agent.md](example-ai-agent.md) | exists |
| AI agent, one Durable Object per agent | [example-ai-agent.md](example-ai-agent.md); no framework or Vite setup | partial |
| Per-user code runner via a sandbox SDK | `loader-and-stubs` (Worker Loader, V8 isolates only) | partial |
| Multiplayer / realtime | [example-realtime-cursors.md](example-realtime-cursors.md) | exists (beyond) |

## Known differences that matter

- A script whose default export is `{ fetch: () => ... }` (a property holding an arrow function) answered 502 under `workerkit serve` in our check; the method form `async fetch() {}` works. Not fixed yet.
- `--cpu-ms` is not enforced locally ([bindings.md](bindings.md)); `--wall-ms` and `--memory-mb` are.
