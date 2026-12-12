# kv-notes

A small notes app on KV: save a note under an id, view it, list notes with a prefix filter and cursor paging (two per page, on purpose), and delete. Notes expire after one hour.

## Uses

KV namespace `NOTES` (values, metadata, `expirationTtl`, `list` with `prefix` and `cursor`).

## Run it locally

```
workerkit dev workers/examples/kv-notes
```

Then open `http://kv-notes.localhost:8787` (change the port with `--listen 127.0.0.1:<port>`; the `X-Worker: kv-notes` header also works for API calls). Local settings: `wrangler.toml`.

KV is in memory unless `VALKEY_ADDR` points at a Valkey/Redis.

## Deploy it

```
DPLY_TOKEN=... workerkit deploy workers/examples/kv-notes
```

Or self-host the engine (docs/workers/self-host.md) and deploy there.

## API

```
PUT /notes/<id>  (body = text)
-> ok
```
```
GET /notes/<id>
-> {"value":"hello","metadata":{"at":1797034535441}}
```
```
GET /notes?prefix=a&cursor=...
-> {"keys":[{"name":"a1","metadata":{...}}],"list_complete":false,"cursor":"a1"}
```
```
DELETE /notes/<id>
-> ok
```

## Not covered

Ids are used as-is in the URL, so the page only allows letters, digits, `_`, `.` and `-`. No auth.
