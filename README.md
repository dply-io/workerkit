# workerkit

Run Cloudflare Workers projects on your own machine or server. workerkit reads your
`wrangler.toml` / `wrangler.json(c)`, runs the script on [workerd](https://github.com/cloudflare/workerd)
(Cloudflare's open-source runtime), and serves the bindings itself: KV, R2 (any S3), D1 (libSQL),
Queues, Durable Objects, Cron Triggers, Workflows, service bindings, Hyperdrive, static assets,
rate limiting, the Cache API, Workers AI (any OpenAI-compatible endpoint), Send Email (SMTP) and more.

It is the open-source runtime behind dply base's hosted Workers.

## Quick start

Needs Go 1.26+ and the `workerd` binary (on `PATH`, or set `WORKERD_BIN`; `npm i -g workerd` installs it).

```sh
go install github.com/dply-io/workerkit/cmd/workerkit@latest
workerkit serve ./my-worker          # a project dir, a wrangler file, or a folder of projects
curl http://my-worker.localhost:8787/
```

Every app answers at `NAME.localhost:<port>` (its wrangler `name`), or send `X-Worker: NAME`.

```
workerkit serve TARGET [--listen 127.0.0.1:8787] [--state DIR] [--wall-ms N] [--memory-mb N]
workerkit status | list | logs APP | tail APP [--state DIR]
```

Release tarballs: `make dist VERSION=x.y.z`, install with `WORKERKIT_BASE=<url or dir> sh install.sh`
(checks sha256 against `checksums.txt`).

## Docs

- [COMPATIBILITY.md](docs/COMPATIBILITY.md): what runs, what was tested, known gaps
- [bindings.md](docs/bindings.md): every binding, with a page each in [docs/](docs)
- Runnable samples in [examples/](examples), each with a `scripts/try-*.sh`

## Status

Early. Tested against real workerd, but the API and flags may change before 1.0.
Not affiliated with Cloudflare; "Workers", "wrangler" and "workerd" are Cloudflare's names.

## License

Apache 2.0, see [LICENSE](LICENSE).
