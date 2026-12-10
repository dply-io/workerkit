# Static assets

```toml
[assets]
directory = "./public"                  # read by the CLI/dashboard when uploading
binding = "ASSETS"                      # optional: env.ASSETS.fetch(request) reads the same files
not_found_handling = "none"             # none (default), 404-page, single-page-application
html_handling = "auto-trailing-slash"   # also force-trailing-slash, drop-trailing-slash, none
run_worker_first = false                # true: the worker sees every request, assets only through the binding
```

Files are served by the host itself, before the worker is considered: **a request for a file never wakes a sleeping worker**. A request with no matching file goes to the worker (or answers 404 when the worker has no `main`, an assets-only site). Only `GET` and `HEAD` are answered from files.

- Lookup: `/` is `index.html`; `/about` is `about.html` or `about/index.html` (the latter redirects to `/about/` with 307); `/dir/` is `dir/index.html`. `html_handling` picks the canonical form as on Cloudflare.
- `not_found_handling = "single-page-application"`: a navigation request (`Sec-Fetch-Mode: navigate` or `Accept: text/html`) with no file gets `/index.html` with 200; `"404-page"`: the nearest `404.html` up the path, with status 404. Both answer without waking the worker.
- Responses carry `ETag` and `Cache-Control: public, max-age=0, must-revalidate`, `Content-Type` by extension, `Range` and `If-None-Match` (304).
- `_headers` (a path pattern line, then indented `Name: value` lines; `*` matches anything) and `_redirects` (`/from /to [status]`, a trailing `*` in the source fills `:splat`) are honored and are never served as files.
- `env.ASSETS.fetch(request)` answers from the worker's own assets with `not_found_handling` applied, so a worker can wrap its static files.

Upload: the CLI reads `directory`; the deploy API takes `"assets": {"/index.html": "<base64>", ...}` next to `wrangler` and `script` (leave `script` out for an assets-only worker). Each deploy sends the whole set; up to 20,000 files of 25 MiB each, and paths cannot contain `..`. Total request body limit 128 MiB.

Differences: `run_worker_first` takes only `true`/`false` (route patterns count as true); `_headers` supports one value per header name and no `!` detach; `_redirects` has no proxying (status 200) or placeholders other than `:splat`; assets are on the host's disk (a PVC on Kubernetes, W6), not in object storage.

Sample: `examples/assets-site`, `sh scripts/try-assets.sh` (shows that file requests cause no wake). Tests: `go test ./host`.
