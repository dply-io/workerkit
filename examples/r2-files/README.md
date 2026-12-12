# r2-files

A file box on R2: pick a file in the browser and upload it, list the bucket (flat or grouped into folders, two keys per page), peek at the first bytes with an HTTP `Range` request, download, and delete. A button also runs a multipart upload (a 5 MiB part plus a tail).

## Uses

R2 bucket `FILES` (`put`, `get` with `range`, `head`, `delete`, `list` with `prefix`/`delimiter`/`cursor`, multipart upload).

## Run it locally

```
workerkit dev workers/examples/r2-files
```

Then open `http://r2-files.localhost:8787` (change the port with `--listen 127.0.0.1:<port>`; the `X-Worker: r2-files` header also works for API calls). Local settings: `wrangler.toml`.

Needs an S3 endpoint: `R2_S3_ENDPOINT`, `R2_S3_ACCESS_KEY`, `R2_S3_SECRET_KEY`, `R2_S3_BUCKET` (add `R2_S3_MAKE_BUCKET=1` to create it). See docs/workers/r2.md. Open it as `http://r2-files.localhost:<port>` so the Download links reach the Worker.

## Deploy it

```
DPLY_TOKEN=... workerkit deploy workers/examples/r2-files
```

Or self-host the engine (docs/workers/self-host.md) and deploy there.

## API

```
PUT /f/<key>  (body = the file)
-> {"key":"demo/hello.txt","size":11,"etag":"5eb6..."}
```
```
GET /f/<key>  (Range: bytes=0-4 gives 206)
-> hello
```
```
GET /list?prefix=demo/&delimiter=/
-> {"keys":["demo/hello.txt"],"prefixes":["demo/sub/"],"truncated":false}
```
```
DELETE /f/<key>
-> deleted
```
```
POST /multipart/<key>
-> {"size":5242884,"etag":"...-2"}
```

## Not covered

The upload goes through the Worker, so it is bounded by the Worker's request size limits; for big files presign a URL instead. No auth.
