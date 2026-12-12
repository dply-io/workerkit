# rust-chat-cli

A command-line chat client in Rust. It posts messages to a chat room, prints its history, watches it live over a WebSocket, or runs an interactive chat from stdin. It shows the Rust actor SDK (`sdk/rust`): `action` over HTTP, `connect` and `on` for events. The room is an actor in the [actors-chat](../actors-chat) example.

## Prerequisites

Rust (cargo), a `workerd` binary in `WORKERD_BIN`, and a built `workerkit`.

## Run

```
# terminal 1
workerkit serve --dir workers/examples/actors-chat --addr 127.0.0.1:8100 --gateway 127.0.0.1:9100 --state /tmp/wk-chat
# terminal 2 (the Rust client routes by host name, so use actors-chat.localhost)
cd workers && export WORKERKIT_URL=http://actors-chat.localhost:8100
cargo run -p rust-chat-cli -- --room rust say ann "hello from rust"
cargo run -p rust-chat-cli -- --room rust history 5
cargo run -p rust-chat-cli -- --room rust watch 6          # prints messages as they arrive
cargo run -p rust-chat-cli -- --room rust chat zed         # type lines; Ctrl-D ends
```

Hosted: `WORKERKIT_URL=https://actors.workers.base.dply.io/v1/actors-chat WORKERKIT_TOKEN=...`.

## Output (real run: say, say, history 5, then watch 6 while another say ran 3 s in)

```
ann: hello from rust
bob: hi ann
ann: hello from rust
bob: hi ann
watching for 6s
room: welcome
bob: live one
bob: live one
```

(`room: welcome` is the actor's own timer message; the last line appears twice because the `say` that sent it printed it too.) `printf 'first line\nsecond line\n' | rust-chat-cli --room cli chat zed` printed `zed: first line` and `zed: second line`.

## Not covered

Reconnects; the client cannot send an `X-Worker` header, so a local workerkit must be reached by host name.
