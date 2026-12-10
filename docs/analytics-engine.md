# Analytics Engine

```toml
[[analytics_engine_datasets]]
binding = "HITS"
dataset = "page_hits"      # letters, digits and _ ; the table name for SQL
```

```js
env.HITS.writeDataPoint({ indexes: ["home"], blobs: ["Mozilla/5.0", "ad"], doubles: [1, 12.5] });
```

`writeDataPoint` returns at once (the point is sent in the background and does not hold up the response). A point has at most one index (96 bytes), 20 blobs (strings; `ArrayBuffer`s are read as UTF-8; `null` allowed), 20 doubles, and 16 KB of index and blobs together. Unlike a local simulator, **the points are stored**.

Backing: the tenant's own libSQL database (the same sqld as D1, `D1_SQLD_URL`), one table per dataset with Cloudflare's column names: `timestamp` (milliseconds since the epoch), `index1`, `blob1` to `blob20`, `double1` to `double20`, and `_sample_interval` (always 1, nothing is sampled). The table is created on first write.

Reading: the engine API has `POST /analytics/sql` (header `X-Org`, body the SQL text or `{"sql": "..."}`), which answers `{"meta": [{"name": ...}], "data": [{...}], "rows": n}`. Only a single read-only `SELECT` (or `WITH ... SELECT`) is accepted, at most 10,000 rows, against the org's own datasets; anything else (`;`, `PRAGMA`, `ATTACH`, writes, `load_extension`) is refused.

```
POST /analytics/sql   SELECT index1 AS page, SUM(_sample_interval) AS hits FROM page_hits GROUP BY index1 ORDER BY hits DESC
```

Differences: the SQL dialect is SQLite's, not ClickHouse's (no `quantileWeighted`, `toStartOfInterval`, `FORMAT`; use `COUNT(*)`, `strftime`, `datetime(timestamp/1000, 'unixepoch')`); there is no retention limit or sampling; the 25 data points per invocation limit is not enforced; the Cloudflare HTTP API URL shape is not provided, only the route above. Not configured without `D1_SQLD_URL`.

Sample: `examples/analytics-hits`, `sh scripts/try-analytics.sh` (needs the sqld container from d1.md; the script queries through a development route `/_dev/analytics/sql` of the CLI). Tests: `D1_SQLD_URL=... D1_SQLD_ADMIN_URL=... go test ./analytics` (the read-only guard tests need no sqld).
