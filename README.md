# workerkit

Run Cloudflare Workers projects on your own machine or server. workerkit reads your
`wrangler.toml` / `wrangler.json(c)`, runs the script on [workerd](https://github.com/cloudflare/workerd)
(Cloudflare's open-source runtime), and serves the bindings itself: KV, R2 (any S3), D1 (libSQL),
Queues, Durable Objects, Cron Triggers, Workflows, service bindings, Hyperdrive, static assets,
rate limiting, the Cache API, Workers AI (any OpenAI-compatible endpoint), Send Email (SMTP) and more.

It is the open-source runtime behind dply base's hosted Workers.

## Install

```sh
curl -fsSL https://raw.githubusercontent.com/dply-io/workerkit/main/install.sh | sh   # latest release, sha256-checked, into ~/.local/bin
# or
go install github.com/dply-io/workerkit/cmd/workerkit@latest
```

workerkit runs your code on `workerd`: put it on `PATH` or set `WORKERD_BIN` (`npm i -g workerd` installs it).
The Docker image in [selfhost/](selfhost) bundles both.

## Quick start

```sh
workerkit serve ./my-worker          # a project dir, a wrangler file, or a folder of projects
curl http://my-worker.localhost:8787/
```

Every app answers at `NAME.localhost:<port>` (its wrangler `name`), or send `X-Worker: NAME`.

```
workerkit serve TARGET [--listen 127.0.0.1:8787] [--state DIR] [--wall-ms N] [--memory-mb N]
workerkit status | list | logs APP | tail APP [--state DIR]
workerkit deploy [DIR] [--name N]    # to dply base's hosted cloud (DPLY_TOKEN)
```

## Actors, workflows and streams

`js/` holds three small libraries (plain ESM, no build step) on top of Durable Objects:
**actors** (state, actions, events over WebSockets, SQLite, schedules, a client),
**workflows** (durable steps, sleeps, retries) and **streams** (append-only HTTP streams with
long-poll and SSE). Try `examples/actors-chat` and `examples/actors-workflow`.

## Run it in production

- [Docker Compose](docs/self-host-docker.md), [Kubernetes](docs/self-host-kubernetes.md), [a VM with systemd](docs/self-host-vm.md); overview and what state lives where: [self-host.md](docs/self-host.md)
- Hosted: [dply base](https://base.dply.io/docs/cloud) runs workerkit for you, next to managed Postgres, MySQL, SQLite and Valkey.

## Docs

- [COMPATIBILITY.md](docs/COMPATIBILITY.md): what runs, what was tested, known gaps
- [bindings.md](docs/bindings.md): every binding, with a page each in [docs/](docs)
- Runnable samples in [examples/](examples), each with a `scripts/try-*.sh`

## Help

Questions and bugs: [GitHub issues](https://github.com/dply-io/workerkit/issues), or hello@dply.io.

## Status

Early. Tested against real workerd, but the API and flags may change before 1.0.
Not affiliated with Cloudflare; "Workers", "wrangler" and "workerd" are Cloudflare's names.

## License

Apache 2.0, see [LICENSE](LICENSE).
