# actors-chat

A chat room per key. Messages are stored in the room actor's SQLite database and pushed to everyone connected over a WebSocket the moment they are saved. Open the page in two tabs, join the same room and talk to yourself; reload and the history returns. A second after a room is first created, the room itself posts "welcome" from a scheduled alarm.

Open it at `/` and use it: every button calls the example's real API, and the Wire panel shows the request that was made and the raw response.

## What it uses

`@workerkit/actors`: actions, `c.broadcast`, `c.schedule.after`, WebSocket connections. The worker also serves the actors JS client at `/client.js` (it is imported from `workers/js/actors/client.js`); the page `public/index.html` uses it for the live connection and plain `fetch` for sending. Bundle with `node workers/js/bundle.mjs actors-chat`.

## Run it locally

```
export WORKERD_BIN=/path/to/workerd      # or have workerd on PATH
workerkit dev workers/examples/actors-chat
# then open http://actors-chat.localhost:8787/   (or send the header  X-Worker: actors-chat  to http://127.0.0.1:8787/)
```

`workerkit dev` serves on `127.0.0.1:8787` by default (`--listen` changes it) and keeps state in `./.workerkit`. See `docs/workers/dev.md`.

## Deploy it

```
export DPLY_TOKEN=...                      # a dply base token
workerkit deploy workers/examples/actors-chat
```

Or self-host the engine and deploy to it ( `docs/workers/deploy.md`, `docs/workers/self-host.md` ). The worker script is already bundled in `src/index.js`.

## API

- `POST /actors/chat/%5B%22lobby%22%5D/action/say`
```
{"args":["ann","hi"]}
-> {"ok":true,"value":{"id":2,"who":"ann","text":"hi","at":1797034566713}}
```
- `POST /actors/chat/%5B%22lobby%22%5D/action/history`
```
{"args":[50]}
-> {"ok":true,"value":[{"id":1,"who":"room","text":"welcome","at":1797034565713}]}
```
- WebSocket `/actors/chat/%5B%22lobby%22%5D/connect`
  - client sends {"t":"sub","event":"message"}
  - server pushes {"t":"event","event":"message","args":[{"id":3,...}]}

## Not covered

No usernames or auth (anyone can post as anyone), no message deletion, no paging of old history beyond the last N rows.
