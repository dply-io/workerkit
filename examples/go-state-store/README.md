# go-state-store

A guestbook web server written in Go that has no database. Each guestbook is one actor in the [actors-chat](../actors-chat) worker (SQLite inside a Durable Object), and the Go server just calls it through the actors SDK. Restart the server and every entry is still there. Open `/` for a page where you add and list entries and see the request and raw JSON.

## Prerequisites

Go, a `workerd` binary in `WORKERD_BIN`, and a built `workerkit`.

## Run

```
# terminal 1: the actor that stores the data
workerkit serve --dir workers/examples/actors-chat --addr 127.0.0.1:8100 --gateway 127.0.0.1:9100 --state /tmp/wk-chat
# terminal 2: the Go server
cd workers && go run ./examples/go-state-store -actors http://127.0.0.1:8100 -worker actors-chat -listen 127.0.0.1:8080
open http://127.0.0.1:8080/
```

Hosted actors: `-actors https://actors.workers.base.dply.io/v1/actors-chat` with `DPLY_ACTORS_TOKEN`, no `-worker`.

## API

| Route | What it does |
|---|---|
| `GET /` | the demo page |
| `GET /book/{name}` | the last 100 entries of a book |
| `POST /book/{name}` | add `{"who": "...", "text": "..."}`; 400 without `text` |

```
POST /book/demo   {"who":"ann","text":"hi from node"}
-> {"at":1797034397621,"id":4,"text":"hi from node","who":"ann"}
GET /book/demo
-> [{"at":1797034306923,"id":1,"text":"hello over HTTP","who":"go"}, ... ,{"id":4,"text":"hi from node","who":"ann"}]
POST /book/demo   {}   -> 400 {"error":"want {who, text}"}
```

(Real output of a run; the book "demo" already held the entries the go-chat-client wrote, because books are rooms of the same actor.)

## Not covered

Auth on the Go server (it is open), deleting entries, paging past 100.
