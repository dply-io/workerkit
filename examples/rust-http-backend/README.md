# rust-http-backend

A small HTTP server written in Rust (`tiny_http`) that keeps all its state in an actor instead of a database. Each room is one actor in the [actors-chat](../actors-chat) worker; the Rust server calls its `say` and `history` actions through the Rust SDK (`sdk/rust`). Restart the server and the messages are still there. Open `/` for a page where you post and load messages and see the request and raw JSON.

## Prerequisites

Rust (cargo), a `workerd` binary in `WORKERD_BIN`, and a built `workerkit`.

## Run

```
# terminal 1: the actor that stores the data
workerkit serve --dir workers/examples/actors-chat --addr 127.0.0.1:8100 --gateway 127.0.0.1:9100 --state /tmp/wk-chat
# terminal 2: the Rust server (the Rust client routes by host name, so use actors-chat.localhost)
cd workers && WORKERKIT_URL=http://actors-chat.localhost:8100 PORT=3000 cargo run -p rust-http-backend
open http://127.0.0.1:3000/
```

Hosted actors: `WORKERKIT_URL=https://actors.workers.base.dply.io/v1/actors-chat WORKERKIT_TOKEN=...`.

## API

| Route | What it does |
|---|---|
| `GET /` | the demo page |
| `GET /rooms/{room}/messages` | the last 50 messages |
| `POST /rooms/{room}/messages` | add `{"who": "...", "text": "..."}`; 400 if either is missing |

```
POST /rooms/demo/messages   {"who":"ann","text":"hi from node"}
-> {"at":1797034397637,"id":5,"text":"hi from node","who":"ann"}
GET /rooms/demo/messages
-> [{"at":1797034306923,"id":1,"text":"hello over HTTP","who":"go"}, ... ,{"id":5,"text":"hi from node","who":"ann"}]
POST /rooms/demo/messages   {}   -> 400 {"error":"want {\"who\":..., \"text\":...}"}
```

## Not covered

Auth on the Rust server (it is open), live events (see [rust-chat-cli](../rust-chat-cli) for those).
