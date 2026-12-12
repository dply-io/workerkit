# go-chat-client

A Go program that uses a chat room as if it were a library. It posts a message over plain HTTP, opens a WebSocket to the same room, posts a second message over the socket, and prints the live `message` events the room sends back. It shows the Go actor SDK (`sdk/go/actors`): `Call` for actions, `Connect` and `On` for events.

It is a client, not a worker: it talks to the [actors-chat](../actors-chat) example.

## Prerequisites

Go, a `workerd` binary in `WORKERD_BIN`, and a built `workerkit` (`cd workers && go build -o /tmp/workerkit ./cmd/workerkit`).

## Run

```
# terminal 1: the chat actor
workerkit serve --dir workers/examples/actors-chat --addr 127.0.0.1:8100 --gateway 127.0.0.1:9100 --state /tmp/wk-chat
# terminal 2
cd workers && go run ./examples/go-chat-client -url http://127.0.0.1:8100 -worker actors-chat
```

`-worker` sets the `X-Worker` header a local workerkit routes by. Hosted: `-url https://actors.workers.base.dply.io/v1/actors-chat` with `DPLY_ACTORS_TOKEN` set, and no `-worker`. `-room` picks the room (default: a fresh one per run).

## Output (real run)

```
event  message  #1 go: hello over HTTP
action say (HTTP)  -> #1
event  message  #2 go: hello over the socket
action say (WS)    -> #2
history            -> 2 messages
```

## Not covered

Reconnects, and the other events of the room (the `welcome` timer message is ignored here).
