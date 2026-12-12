# analytics-hits

A page-hit counter on Analytics Engine. Buttons visit `/page/<name>`, which records a data point (page, browser, referrer, a count and a timing) and answers at once. A SQL box then totals the hits.

## Uses

Analytics Engine dataset `HITS` (`writeDataPoint`).

## Run it locally

```
workerkit dev workers/examples/analytics-hits
```

Then open `http://analytics-hits.localhost:8787` (change the port with `--listen 127.0.0.1:<port>`; the `X-Worker: analytics-hits` header also works for API calls). Local settings: `wrangler.toml`.

Needs libSQL `sqld`: `D1_SQLD_URL` and `D1_SQLD_ADMIN_URL` (see docs/workers/analytics-engine.md).

## Deploy it

```
DPLY_TOKEN=... workerkit deploy workers/examples/analytics-hits
```

Or self-host the engine (docs/workers/self-host.md) and deploy there.

## API

```
GET /page/home?from=ad
-> counted home
```
```
POST /_dev/analytics/sql  (workerkit only)  SELECT index1 AS page, SUM(_sample_interval) AS hits FROM page_hits GROUP BY index1
-> {"data":[{"hits":2,"page":"home"}],"rows":1}
```

## Not covered

A Worker cannot read its own data points. Reading is `POST /analytics/sql` on a deployed engine (header `X-Org`) or `/_dev/analytics/sql` under workerkit; the SQL dialect is SQLite's.
