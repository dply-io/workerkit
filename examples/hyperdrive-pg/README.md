# hyperdrive-pg

A Worker talking to real PostgreSQL. The page shows the server version and the connection details the binding hands out (never the password), then inserts and lists rows in a `notes` table. The file carries its own small Postgres client (SCRAM-SHA-256) so no npm package is needed.

## Uses

Hyperdrive binding `DB`, `cloudflare:sockets`, `nodejs_compat`.

## Run it locally

```
workerkit dev workers/examples/hyperdrive-pg
```

Then open `http://hyperdrive-pg.localhost:8787` (change the port with `--listen 127.0.0.1:<port>`; the `X-Worker: hyperdrive-pg` header also works for API calls). Local settings: `wrangler.toml`.

Needs a PostgreSQL URL for the binding: set `CLOUDFLARE_HYPERDRIVE_LOCAL_CONNECTION_STRING_DB=postgres://user:pass@host:port/db` (the wrangler.toml `localConnectionString` is the fallback), or deployed `PUT /workers/<name>/hyperdrive/DB`. Without it the page still loads and the buttons answer 503.

## Deploy it

```
DPLY_TOKEN=... workerkit deploy workers/examples/hyperdrive-pg
```

Or self-host the engine (docs/workers/self-host.md) and deploy there.

## API

```
GET /  (Accept: application/json)
-> {"version":"PostgreSQL 17...","host":"...","port":6432,"user":"app.demo","database":"app","connectionStringHasPassword":true}
```
```
POST /notes  {"text":"hi"}
-> {"id":1}
```
```
GET /notes
-> [{"id":"1","text":"hi"}]
```

## Not covered

The simple query protocol has no parameters, so values are quoted by hand (`lit()`); a real app should use `pg` or `postgres`. Rows come back as text.
