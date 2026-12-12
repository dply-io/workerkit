# do-counter

A Durable Object counter. A Durable Object is one small server per name with its own SQLite database. Pick a counter name and hit it: the count is stored in that object, survives restarts, and is shared by everyone using the same name. You can also set an alarm (the object wakes itself later and bumps a `fired` counter) and open a WebSocket that stays connected while the object hibernates between messages.

Open it at `/` and use it: every button calls the example's real API, and the Wire panel shows the request that was made and the raw response.

## What it uses

Raw Durable Objects (`state.storage.sql`, `setAlarm`, `acceptWebSocket` with the hibernation API) bound as `COUNTER`. Plain JS (`src/index.js`); the page is `public/index.html`.

## Run it locally

```
export WORKERD_BIN=/path/to/workerd      # or have workerd on PATH
workerkit dev workers/examples/do-counter
# then open http://do-counter.localhost:8787/   (or send the header  X-Worker: do-counter  to http://127.0.0.1:8787/)
```

`workerkit dev` serves on `127.0.0.1:8787` by default (`--listen` changes it) and keeps state in `./.workerkit`. See `docs/workers/dev.md`.

## Deploy it

```
export DPLY_TOKEN=...                      # a dply base token
workerkit deploy workers/examples/do-counter
```

Or self-host the engine and deploy to it ( `docs/workers/deploy.md`, `docs/workers/self-host.md` ). The worker script is already bundled in `src/index.js`.

## API

- `GET /hit/demo`
```
-> {"count":1}
```
- `GET /state/demo`
```
-> {"count":1,"fired":0}
```
- `GET /alarm/demo?in=2`
```
-> alarm set
```
- WebSocket `/ws/demo`
  - send: hello
  - receive: 2: hello   (and the counter goes up)

## Not covered

No auth, one counter per name forever (no reset or delete), the alarm sets only one pending alarm per object.
