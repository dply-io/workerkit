# Deploying

Engine API (behind the engine token; the web app sets `X-Org`):

```
PUT /workers/<name>
X-Org: <org id>
{"wrangler_file": "wrangler.toml", "wrangler": "<file text>", "script": "<bundled ES module>"}
-> {"name": "...", "url": "https://<name>.workers.base.dply.io", "awake": false}

GET /workers/<name>  ->  {"name": "...", "awake": true}
```

The script must be one bundled file (`wrangler deploy --dry-run --outdir dist` makes it). Names are global, `a-z0-9-`, up to 63 characters, and owned by the org that first deployed them. Redeploying stops the old version; the next request starts the new one.

Enable with `WORKERS_ROOT` (and `WORKERD_BIN`, `WORKERS_ADDR`, `WORKERS_GATEWAY`, `WORKERS_DOMAIN`, `WORKERS_IDLE`, `VALKEY_ADDR`) on the engine; see `workersaas/workersaas.go`. Requests go to the host on `WORKERS_ADDR` with `Host: <name>.workers.base.dply.io`.

Config formats: `wrangler.toml` (full TOML 1.0: multi-line arrays, dotted keys, multi-line strings), `wrangler.json` and `wrangler.jsonc` (comments and trailing commas allowed, as `npm create cloudflare` writes them). Send the format in `wrangler_file`; the CLI picks whichever of the three is in the directory. `main` points at the source file only for the CLI to read: a deploy takes the already-bundled module (`wrangler deploy --dry-run --outdir dist` makes it).

## From the command line

`workerkit deploy` builds the request above for you:

```
export DPLY_TOKEN=...              # an API token: Settings, API tokens
workerkit deploy examples/kv-notes
workerkit deploy ./my-worker --name my-worker
workerkit deploy --example do-counter --name my-counter
```

It reads the wrangler file in the folder (`wrangler.toml`, `wrangler.json` or `wrangler.jsonc`), the bundled script `main` points at, and the files in the `[assets]` directory, and sends them in one `PUT /workers/<name>`. Precompiled `.wasm` files next to the script go along as modules, because workerd cannot compile WebAssembly at run time. The answer is printed: the name, the URL and whether it is awake.

| Flag or variable | Meaning |
|---|---|
| `DPLY_TOKEN` | Required. The API token. |
| `DPLY_BASE` or `--base` | The API URL. Default `https://base.dply.io/api`. Point it at your own engine to self-host. |
| `--name` | The worker name. Default: the `name` in the wrangler file. |
| `--example` | Deploy a bundled example instead of a folder. A multi-worker example needs this. |

## Bundle first

The script must be one ES module. If your project has imports, bundle it:

```
npx wrangler deploy --dry-run --outdir dist
# then set  main = "dist/index.js"  in wrangler.toml
```

If `main` points at a file that does not exist, deploy stops and says so.

## Redeploys and names

Redeploying a name replaces the old version: the old one is stopped and the next request starts the new one. Names are unique across all organizations, and the first organization to deploy a name owns it. Names use `a-z`, `0-9` and `-`, up to 63 characters. The URL is `https://<name>.workers.base.dply.io`.

## Check it

```
curl -s https://<name>.workers.base.dply.io/
curl -s -H "Authorization: Bearer $DPLY_TOKEN" https://base.dply.io/api/workers/<name>
```

The first request wakes the worker. The second asks the engine for its state (`awake`).

## Errors

- `401`: the token is missing or wrong.
- An error with a message: the wrangler file did not parse, or a setting such as a cron expression is not valid. The CLI prints the status and the body.
- A worker that deploys but answers `500` has a bug in the script. Read its logs: `workerkit logs <name>` on your own engine, **Logs** on the worker's page on dply base.

## Self-hosting

Your own engine accepts the same `PUT`. Set `DPLY_BASE` to its URL and `DPLY_TOKEN` to the engine token. See [self-host.md](self-host.md). The hosted service adds metering, per-organization isolation and the console. Related: [dev.md](dev.md) for running a worker locally first, and [migrate.md](migrate.md) if the worker comes from Cloudflare.
