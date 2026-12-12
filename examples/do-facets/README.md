# do-facets

A Durable Object facet is a class that runs inside another object and keeps its own SQLite database. Here a `Parent` object hosts a `Child` facet: each bump adds a row to the child's private table and the parent reports the child's row count next to how many alarms its own storage has seen. The page has a bump button and a button that sets a 2-second alarm on the parent.

Open it at `/` and use it: every button calls the example's real API, and the Wire panel shows the request that was made and the raw response.

## What it uses

Durable Object facets (`this.ctx.facets.get`, `this.ctx.exports`), the modern `extends DurableObject` class style and alarms. Needs `compatibility_date = "2026-01-01"`. `GET /` shows the demo page to a browser (`Accept: text/html`) and the JSON API to everything else: the page is inlined in `src/index.js` rather than a static asset, because `/` is also the API's route and an asset would shadow it. (Edit the page by editing the `PAGE` string.)

## Run it locally

```
export WORKERD_BIN=/path/to/workerd      # or have workerd on PATH
workerkit dev workers/examples/do-facets
# then open http://do-facets.localhost:8787/   (or send the header  X-Worker: do-facets  to http://127.0.0.1:8787/)
```

`workerkit dev` serves on `127.0.0.1:8787` by default (`--listen` changes it) and keeps state in `./.workerkit`. See `docs/workers/dev.md`.

## Deploy it

```
export DPLY_TOKEN=...                      # a dply base token
workerkit deploy workers/examples/do-facets
```

Or self-host the engine and deploy to it ( `docs/workers/deploy.md`, `docs/workers/self-host.md` ). The worker script is already bundled in `src/index.js`.

## API

- `GET /`
```
(Accept: application/json, or any non-browser client)
-> {"facetCount":1,"alarmsFired":0}   (each call adds a row to the facet)
```
- `GET /alarm`
```
-> alarm in 2 s
```

## Not covered

One fixed parent (`p`) and one facet (`kid`); reading the count also bumps it, which is how the original API behaved.
