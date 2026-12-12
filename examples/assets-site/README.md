# assets-site

Static files and a Worker side by side. This page, its stylesheet and the other pages are files in `public/`, served by the host without starting the Worker. `_headers` adds headers to `/app.css`, `_redirects` redirects `/old-about` (301) and `/blog/*` (302), and the Worker answers `/api/hello` and reads a file through `env.ASSETS`.

## Uses

`[assets]` directory `./public` with binding `ASSETS`, `_headers`, `_redirects`.

## Run it locally

```
workerkit dev workers/examples/assets-site
```

Then open `http://assets-site.localhost:8787` (change the port with `--listen 127.0.0.1:<port>`; the `X-Worker: assets-site` header also works for API calls). Local settings: `wrangler.toml`; nothing else to configure.

## Deploy it

```
DPLY_TOKEN=... workerkit deploy workers/examples/assets-site
```

Or self-host the engine (docs/workers/self-host.md) and deploy there.

## API

```
GET /about
-> the about page (a file, no Worker)
```
```
GET /app.css
-> the stylesheet with `X-From: assets` and `Cache-Control: public, max-age=3600`
```
```
GET /old-about
-> 301 to /about
```
```
GET /api/hello
-> {"hello":"from the worker"}
```
```
GET /from-assets
-> the worker fetched /about from its assets: 200, 1123 bytes, title "about ..."
```

## Not covered

A miss goes to the Worker (404 text). Set `not_found_handling` in wrangler.toml for `404.html` or single-page-app behaviour.
