# workerkit dev

```
cd my-worker          # has a wrangler.toml, wrangler.json or wrangler.jsonc
workerkit dev         # http://my-worker.localhost:8787/
```

`workerkit dev [TARGET]` is `workerkit serve` with development defaults:

- TARGET is a project directory, a wrangler config file, or a folder of projects; it defaults to the current directory.
- State (Durable Object data, KV in memory, the admin socket) lives in `./.workerkit`. Add it to `.gitignore`. `--state DIR` changes it.
- It polls every 500 ms for changes to the wrangler config, the `main` script, `.dev.vars` and the `[assets]` directory, and redeploys the app when one changes. Durable Object data survives a reload. A config that fails to load is logged (`reload ... failed`) and the previous version keeps running; a script with a syntax error is not detected until a request reaches it.
- There is no build step: `main` must be the module workerd runs. Bundle first (`node js/bundle.mjs <example>` for the examples here, or `wrangler deploy --dry-run --outdir dist`) and edit the source in a second terminal; the bundle's change triggers the reload.

All `serve` flags work (`--listen`, `--gateway`, `--idle`, `--wall-ms`, `--memory-mb`). Needs a `workerd` binary: `WORKERD_BIN`, or `workerd` on `PATH`. Requests for a worker are routed by hostname (`NAME.localhost:8787`) or the `X-Worker: NAME` header.
