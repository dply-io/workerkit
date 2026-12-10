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
