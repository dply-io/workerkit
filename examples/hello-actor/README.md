# hello-actor

The smallest possible actor. Type a key, say hello, and the actor stores each greeting in its own SQLite table and numbers it. Different keys are different actors with separate histories, and the data survives the actor sleeping. The page at `/` lets you greet and list the history and shows each raw request and response.

Open it at `/` and use it: every button calls the example's real API, and the Wire panel shows the request that was made and the raw response.

## What it uses

`@workerkit/actors` (Durable Objects with SQLite underneath). Bundled from `src/app.js` to `src/index.js` with `node workers/js/bundle.mjs hello-actor`; commit both. The page is `public/index.html` (an `[assets]` directory, served without waking the worker).

## Run it locally

```
export WORKERD_BIN=/path/to/workerd      # or have workerd on PATH
workerkit dev workers/examples/hello-actor
# then open http://hello-actor.localhost:8787/   (or send the header  X-Worker: hello-actor  to http://127.0.0.1:8787/)
```

`workerkit dev` serves on `127.0.0.1:8787` by default (`--listen` changes it) and keeps state in `./.workerkit`. See `docs/workers/dev.md`.

## Deploy it

```
export DPLY_TOKEN=...                      # a dply base token
workerkit deploy workers/examples/hello-actor
```

Or self-host the engine and deploy to it ( `docs/workers/deploy.md`, `docs/workers/self-host.md` ). The worker script is already bundled in `src/index.js`.

## API

- `POST /actors/hello/%5B%22demo%22%5D/action/greet`
```
{"args":["ann"]}
-> {"ok":true,"value":{"n":1,"message":"hello, ann"}}
```
- `POST /actors/hello/%5B%22demo%22%5D/action/history`
```
{"args":[]}
-> {"ok":true,"value":[{"id":1,"message":"hello, ann"}]}
```

## Not covered

No auth, no limits beyond truncating names to 40 characters, no way to delete a greeting.
