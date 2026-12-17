# workerkit

[![License](https://img.shields.io/github/license/dply-io/workerkit)](LICENSE)
[![Release](https://img.shields.io/github/v/release/dply-io/workerkit)](https://github.com/dply-io/workerkit/releases/latest)
[![Go Reference](https://pkg.go.dev/badge/github.com/dply-io/workerkit.svg)](https://pkg.go.dev/github.com/dply-io/workerkit)

**Run your Cloudflare Workers project on your own machine or server.**

workerkit reads your `wrangler.toml` / `wrangler.json(c)`, runs the script on
[workerd](https://github.com/cloudflare/workerd) (Cloudflare's open-source runtime) and serves the
bindings itself.

> **Status: early.** Tested against real workerd, but the API and flags may change before 1.0.
> Read the [known gaps](#feature-matrix) first. Not affiliated with Cloudflare.

## Why

- **Keep the Workers programming model** (`fetch`, `env` bindings, Durable Objects) on hardware you control.
- **Start with no services.** KV, Cache, Queues, Workflows and rate limits default to memory. Durable Objects are SQLite files on disk.
- **Plug in your own backends** when you need them: Valkey, any S3, libSQL, Postgres or MySQL, SMTP, any OpenAI-compatible API.
- **One server, many apps.** Point it at a folder of projects. Each app gets a `workerd` process on its first request, which stops when idle.

It is also the open-source runtime behind [dply base](https://base.dply.io/docs/cloud)'s hosted Workers.

## 60-second quickstart

macOS or Linux, amd64 or arm64. Needs `git` and Node (only to install `workerd`).

```sh
curl -fsSL https://raw.githubusercontent.com/dply-io/workerkit/main/install.sh | sh   # sha256-checked, into ~/.local/bin
npm i -g workerd
# if the installer says so, add ~/.local/bin to your PATH:
export PATH="$HOME/.local/bin:$PATH"

git clone https://github.com/dply-io/workerkit && cd workerkit
workerkit serve examples/kv-counter
```

In a second terminal:

```sh
curl http://kv-counter.localhost:8787/   # hi 1
curl http://kv-counter.localhost:8787/   # hi 2
```

For your own project, run `workerkit dev` in its directory: it reloads on change and keeps state in
`./.workerkit`. There is no build step, so `main` must be an already bundled ES module
(`wrangler deploy --dry-run --outdir dist` makes one). Details: [docs/dev.md](docs/dev.md).

Other ways to install: `go install github.com/dply-io/workerkit/cmd/workerkit@latest` (Go 1.26.4+),
or `go build ./cmd/workerkit` in a clone for what is on `main` but not yet released.

### Commands

| Command | What it does |
|---|---|
| `workerkit serve TARGET` | Run a project directory, a wrangler file, or a folder of projects |
| `workerkit dev [TARGET]` | `serve` plus reload on change |
| `workerkit status` / `list` | Server and app state |
| `workerkit logs APP` / `tail APP` | Recent or live output of one app |
| `workerkit deploy [DIR]` | Deploy to dply base's hosted cloud (needs `DPLY_TOKEN`); not needed to self-host |

Apps answer at `NAME.localhost:8787` (the wrangler `name`), or send `X-Worker: NAME`.
`status`, `list`, `logs` and `tail` talk to the running server; pass the same `--state` if you changed it
(for a `dev` server: `--state .workerkit`).

## Feature matrix

Summarised from [docs/COMPATIBILITY.md](docs/COMPATIBILITY.md), which names the example behind each claim.
**Tested** means a test or script run against real workerd. Per-binding pages: [docs/](docs).

| Binding / feature | Status | Backend |
|---|---|---|
| `fetch`, `vars`, `.dev.vars`, version metadata | ✅ tested | built in |
| Static assets (SPA, 404 page, `_headers`, `_redirects`) | ✅ tested | built in |
| Durable Objects (SQLite, alarms, WebSocket hibernation, facets) | ✅ tested | disk |
| Cron Triggers | ✅ tested | built in |
| Service bindings (fetch, RPC, entrypoints, props) | ✅ tested | built in |
| Tail Workers, Dispatch namespaces, Worker Loader | ✅ tested | built in |
| Secrets Store | ✅ tested | state dir, from `.dev.vars` |
| KV, Cache API, rate limiting | ✅ tested | memory, or Valkey (`VALKEY_ADDR`) |
| Queues (retries, DLQ), Workflows | ✅ tested | memory, or Valkey |
| R2 | ✅ tested, needs a backend | any S3 (`R2_S3_ENDPOINT`) |
| D1, Analytics Engine | ✅ tested, needs a backend | libSQL `sqld` (`D1_SQLD_URL`) |
| Hyperdrive | ✅ tested, needs a database | direct TCP, no pooling |
| Workers AI | 🟡 partial: text and embeddings, not Cloudflare's model catalogue | OpenAI-compatible (`AI_BASE_URL`) |
| Send Email | 🟡 partial | SMTP (`SMTP_URL`) |
| Browser Rendering | 🟡 partial | a CDP provider (`BROWSER_CDP_URL`) |
| Containers, Sandboxes | ❌ config loads, nothing runs | |
| Vectorize, Images, Media, Stream, Pipelines, AI Search, mTLS, VPC, legacy blobs | ❌ config loads, use throws | |
| `routes`, custom domains, TLS | ❌ put a reverse proxy in front | |

Memory backends lose their data when workerkit stops.

**Limits and known gaps**

- `--wall-ms` is enforced (504). `--memory-mb` is enforced coarsely, polled once a second. `--cpu-ms` is **not** enforced.
- `script_name` pointing a Durable Object or Workflow at another worker does not work.
- A default export written as `{ fetch: () => ... }` answered 502 in our check. Write `async fetch() {}`.
- No Cloudflare account features: dashboard, analytics UI, versions or gradual deploys.

## Examples

[examples/](examples) holds runnable projects, in JavaScript and as `go-*` and `rust-*` ports.
[docs/demos.md](docs/demos.md) describes them; `node scripts/conformance.mjs` runs a subset as checks.

| Start here | Shows |
|---|---|
| `kv-counter`, `kv-notes` | KV |
| `d1-users`, `r2-files`, `hyperdrive-pg` | Databases and object storage (need a backend) |
| `do-counter`, `do-facets` | Durable Objects |
| `queue-jobs`, `workflow-demo`, `cron-ticker` | Background work |
| `services`, `dispatch`, `tail`, [`multi-worker`](docs/example-multi-worker.md) | Workers calling workers |
| [`hello-actor`](docs/example-hello-actor.md), `actors-chat`, [`realtime-cursors`](docs/example-realtime-cursors.md) | Actors and WebSockets |
| `ai-chat`, [`ai-agent`](docs/example-ai-agent.md) | Workers AI, tool calling |

## Actors, workflows and streams

[`js/`](js) has three libraries on top of Durable Objects (plain ESM with types, no dependencies):

- **[actors](docs/actors.md)**: state, actions, events over WebSockets, SQLite, schedules, queues, a client
- **[workflows](docs/actors-workflows.md)**: durable steps, sleeps, retries
- **[streams](docs/actors-streams.md)**: append-only HTTP streams with long-poll and SSE

They are not on npm yet; use them from this repo.

## SDKs

| Language | What you can write | Where |
|---|---|---|
| Go | Workers with bindings, compiled to wasm (on `main`, not in v0.2.0) | [docs/sdk-go-worker.md](docs/sdk-go-worker.md) |
| Go | Clients for actors and streams | [docs/sdk-go.md](docs/sdk-go.md) |
| Rust | Workers with [workers-rs](https://crates.io/crates/worker) (build workerkit from `main`) | [docs/sdk-rust-worker.md](docs/sdk-rust-worker.md) |
| Rust | Client for actors and streams (not on crates.io; use a path or git dependency) | [docs/sdk-rust.md](docs/sdk-rust.md) |
| PHP | Call bindings from PHP or Laravel through a bridge Worker (on `main`; not on Packagist) | [docs/sdk-php-bindings.md](docs/sdk-php-bindings.md) |
| PHP | Actor client (not on Packagist) | [sdk/php](sdk/php) |

## How it compares

[docs/compare.md](docs/compare.md) sets workerkit against what other self-hosted, workerd-based engines
typically ship, marking each item exists, partial or missing. In short: local dev, multi-worker folders and
the main bindings are there; moving Durable Object data off Cloudflare and containers are not. The
conformance runner checks that examples work on workerkit; it does **not** compare behaviour with Cloudflare.

## Self-hosting

```sh
docker compose -f selfhost/compose.yaml up --build -d   # builds from this repo
```

Guides: [Docker Compose](docs/self-host-docker.md) · [Kubernetes](docs/self-host-kubernetes.md) ·
[VM with systemd](docs/self-host-vm.md) · [overview](docs/self-host.md)

Read these before you expose it:

- The request port has **no authentication or TLS**. Put a reverse proxy in front.
- Keep the binding gateway (`--gateway`, default `127.0.0.1:9100`) on loopback.
- Run one instance per state directory. It scales up, not out.
- At startup, apps in the state directory that are missing from `TARGET` are **deleted with their data**.
- Shutdown does not drain open requests or WebSockets.
- Back up the state directory. Durable Object data lives there.

## Roadmap

Open gaps, from the docs and the repo. No dates and no promises.

- `workerkit migrate`: copy Durable Object data off Cloudflare ([design note](docs/migrate.md), not built)
- Cross-worker Durable Object and Workflow classes (`script_name`)
- Containers and Sandboxes
- `deploy --dry-run --outdir`, interactive `login` / `link`
- Publishing the JS, Rust and PHP packages to their registries
- Self-hosting guides for Hetzner, Railway and Render

## Contributing

Issues and pull requests: [github.com/dply-io/workerkit](https://github.com/dply-io/workerkit/issues), or hello@dply.io.

```sh
make test                               # go test ./... ; tests needing a backend or workerd are enabled by env vars
node --test "js/*/test/*.test.js"       # JS libraries, Node 22+
node scripts/conformance.mjs hello-actor kv-notes   # run some examples against a real workerd
```

Set `WORKERD_BIN` if `workerd` is not on `PATH`. With no names, the conformance runner also builds the Go and
Rust examples, which is slow and needs rustup's `wasm32-unknown-unknown` target and `worker-build`. If you change what a binding does, update
[docs/COMPATIBILITY.md](docs/COMPATIBILITY.md) and say what you ran to check it.

## License

[Apache 2.0](LICENSE). "Workers", "wrangler" and "workerd" are Cloudflare's names.
