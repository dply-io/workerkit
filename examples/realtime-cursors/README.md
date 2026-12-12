# realtime-cursors

Multiplayer cursors. Move your pointer over the stage and everyone else in the room sees it move, labelled with your name; open the page in another tab or on your phone to try it. Each visitor is one WebSocket connection to a room actor, which keeps every connection's name and position and broadcasts them all on each move. Positions are sent as fractions of the stage so different screen sizes line up.

Open it at `/` and use it: every button calls the example's real API, and the Wire panel shows the request that was made and the raw response.

## What it uses

`@workerkit/actors` connection state (`createConnState`, `onConnect`, `onDisconnect`, `c.conns`, `c.broadcast`). A connection's state lives in its WebSocket attachment, so cursors survive the room sleeping. The worker serves the JS client at `/client.js`; the page is `public/index.html`. Bundle with `node workers/js/bundle.mjs realtime-cursors`.

## Run it locally

```
export WORKERD_BIN=/path/to/workerd      # or have workerd on PATH
workerkit dev workers/examples/realtime-cursors
# then open http://realtime-cursors.localhost:8787/   (or send the header  X-Worker: realtime-cursors  to http://127.0.0.1:8787/)
```

`workerkit dev` serves on `127.0.0.1:8787` by default (`--listen` changes it) and keeps state in `./.workerkit`. See `docs/workers/dev.md`.

## Deploy it

```
export DPLY_TOKEN=...                      # a dply base token
workerkit deploy workers/examples/realtime-cursors
```

Or self-host the engine and deploy to it ( `docs/workers/deploy.md`, `docs/workers/self-host.md` ). The worker script is already bundled in `src/index.js`.

## API

- WebSocket `/actors/room/%5B%22lobby%22%5D/connect?params=%7B%22name%22%3A%22ann%22%7D`
  - client sends {"t":"action","id":1,"name":"move","args":[0.4,0.6]}
  - server replies {"t":"result","id":1,"ok":true,"value":null} and pushes {"t":"event","event":"cursors","args":[{"<connId>":{"name":"ann","x":0.4,"y":0.6}}]}

## Not covered

This one is WebSocket-only, so there are no plain HTTP calls to show; the page's Wire panel shows the frames it sends. No cursor smoothing beyond a CSS transition, no per-room limits.
