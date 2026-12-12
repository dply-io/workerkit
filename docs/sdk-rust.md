# Rust SDK

`workerkit-actors` is a Rust client for workerkit actors (the `@workerkit/actors` Durable Object wrapper) and streams (`@workerkit/streams`). It has the same shape as the JS client (`js/actors/client.js`): get or create an actor by key, call its actions over HTTP, open a WebSocket for live events and actions, send to its queues. Blocking API, no async runtime: `ureq` for HTTP, `tungstenite` (rustls) for WebSockets, `serde_json` for values.

Source: `sdk/rust`. Examples: `examples/rust-chat-cli`, `examples/rust-http-backend`. Not published to crates.io yet; depend on it by path or git:

```toml
[dependencies]
workerkit-actors = { path = "sdk/rust" }
serde_json = "1"
```

## Quickstart

Run the `actors-chat` example (`workerkit serve examples/actors-chat`), then:

```rust
use serde_json::json;
use workerkit_actors::Client;

fn main() -> Result<(), Box<dyn std::error::Error>> {
    let client = Client::new("http://actors-chat.localhost:8787");
    let room = client.actor("chat").get_or_create(["lobby"]);

    // an action over HTTP: args in, the action's return value out (a serde_json::Value)
    let msg = room.action("say", [json!("ann"), json!("hi")])?;
    println!("{msg}");

    // a WebSocket: events pushed by the actor (c.broadcast), and actions over the same socket
    let conn = room.connect(None)?;
    conn.on("message", |args| println!("event: {}", args[0]));
    conn.action("say", [json!("ann"), json!("again")])?;
    std::thread::sleep(std::time::Duration::from_secs(1));
    Ok(())
}
```

## API

| JS | Rust |
|----|------|
| `createClient(url, { token })` | `Client::new(url).with_token(token)` |
| `client.chat.getOrCreate(key)` | `client.actor("chat").get_or_create(key)` |
| `.get(key)` / `.create(key, { input })` | `.get(key)` (never creates, `actor_not_found` on first call) / `.create(key, Some(input))`; `.get_or_create_with_input(key, input)` |
| `handle.say(a, b)` / `handle.action("say", a, b)` | `handle.action("say", [json!(a), json!(b)])`; `handle.action_as::<T>(..)` deserializes the result |
| `handle.send(queue, body, { wait })` | `handle.send(queue, body, Some(wait_ms))` |
| `handle.connect(params)` | `handle.connect(Some(params))` -> `Conn` |
| `conn.on(event, cb)` returns unsubscribe | `conn.on(event, \|args: &[Value]\| ..)` returns a `Subscription`; `.unsubscribe()` |
| `conn.onOpen` / `onClose` | `conn.on_open(cb)` / `conn.on_close(cb)` |
| `conn.action(name, ...args)` | `conn.action(name, [..])` waits up to 30 s for the socket and the result |
| `conn.close()` | `conn.close()` (also on drop) |
| `ActorError { code, message, metadata }` | `Error::Actor { code, message, metadata }`; also `Error::Transport(..)` and `Error::Closed(code)` |

Keys are lists of strings: `"lobby"`, `["org", "room"]`, `vec![..]` or `()` for the empty key. A `Conn` reconnects on its own (250 ms doubling to 10 s), re-subscribes its events, and fails in-flight actions with `connection_lost`. Event callbacks run on the connection's background thread: keep them short, hand work to a channel.

Hosted: use the gateway URL with your worker and the project token.

```rust
let client = Client::new("https://actors.workers.base.dply.io/v1/<worker>").with_token(std::env::var("WORKERKIT_TOKEN")?);
```

The token goes as a Bearer header on HTTP and on the WebSocket upgrade, never in the URL.

### Streams

```rust
let s = client.stream("log", "orders");            // actor `log` = stream(), key "orders"
s.create("application/json", None)?;
s.append_json(&json!({"id": 1}))?;
let r = s.read("-1", None, None)?;                 // r.data: Data::Json(Vec<Value>) | Bytes | None, r.meta.next_offset
let tail = s.tail(None, |item, next_offset| println!("{item}")); // long-polls on a thread
tail.stop();                                       // returns after the current poll
s.delete()?;
```

`Stream::open(url)` takes a full stream URL instead (`.../actors/<name>/<key>/request/`). `append` takes raw bytes plus `AppendOptions` (content type, `seq`, `close`, idempotent `producer`). `tail(None, ..)` starts at the current end. Runnable: `WORKERKIT_URL=http://actors-workflow.localhost:8787 cargo run -p workerkit-actors --example streams` (the `actors-workflow` example has a `log` stream).

## Examples

All run against `actors-chat` served locally (`workerkit serve examples/actors-chat`; `WORKERKIT_URL` defaults to `http://actors-chat.localhost:8787`; set `WORKERKIT_TOKEN` for hosted).

- `rust-chat-cli`: `cargo run -p rust-chat-cli -- --room demo say ann hi`, `history [N]`, `watch [SECS]` (live `message` events), `chat WHO` (stdin lines become messages over the socket).
- `rust-http-backend`: a stateless HTTP server whose state is the actor. `PORT=3000 cargo run -p rust-http-backend`, then `POST /rooms/<room>/messages` with `{"who","text"}` and `GET /rooms/<room>/messages`.

## A Rust worker on workerd (not built here)

Running Rust inside the runtime means the `worker` crate (workers-rs) compiled to `wasm32-unknown-unknown` and packaged by `worker-build` into a module workerd loads. That was not done: this machine has a Homebrew `cargo`/`rustc` 1.96 whose sysroot has no `wasm32-unknown-unknown` standard library (`rustc --target wasm32-unknown-unknown` fails with "can't find crate for `std`"), and `worker-build` is not installed. Needed:

1. a rustup-managed toolchain on `PATH` with `rustup target add wasm32-unknown-unknown` (or a Rust distribution that ships that target);
2. `cargo install worker-build` (it fetches `wasm-bindgen` and, optionally, `wasm-opt`);
3. a worker crate (`crate-type = ["cdylib"]`, `worker` dependency) whose `wrangler.toml` sets `main = "build/worker/shim.mjs"` and `build.command = "worker-build --release"`.

workers-rs can also define a Durable Object (`#[durable_object]`), which would sit beside the JS `Actor` class; whether workerkit's host wrapper (alarm tracking, class migrations) handles it is untested and unverified.
