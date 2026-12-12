# Actors

An actor is one small stateful object: it has a name and a key, it keeps its own state and its own SQLite database, it runs one request at a time, and it can push events to connected clients and wake itself on a timer. Use one for a chat room, a cart, a game lobby, a rate limiter, a long-running order: anything that is "one thing with state".

`@workerkit/actors` is a small ESM library (no dependencies, no build step of its own) that runs on [Durable Objects](durable-objects.md). One Durable Object class hosts every actor of a worker, so `wrangler.toml` never changes as you add actors. It uses only the Durable Object API, so the same code is meant to run on `workerkit serve`, on dply base and on Cloudflare; these docs were checked on `workerkit serve` only.

Two more libraries are built on actors:

- [Workflows](actors-workflows.md): durable multi-step functions (steps, sleeps, retries, waits). A workflow is an actor. Not the same thing as the [Cloudflare Workflows binding](workflows.md).
- [Streams](actors-streams.md): append-only logs with replay and live tail over the Durable Streams HTTP protocol. A stream is an actor.

## What is in the box

| Feature | Page |
|---|---|
| State, ephemeral vars, actions, errors, lifecycle hooks | [actors-state.md](actors-state.md) |
| Events, connections, WebSockets that survive hibernation | [actors-realtime.md](actors-realtime.md) |
| `schedule.after`, `schedule.at`, `cron.every`, `cron.set` on one alarm | [actors-schedules.md](actors-schedules.md) |
| SQLite per actor: `c.db`, `c.sql`, `onMigrate` | [actors-sqlite.md](actors-sqlite.md) |
| Queues with replies, and raw HTTP into an actor | [actors-queues.md](actors-queues.md) |
| Workflows | [actors-workflows.md](actors-workflows.md) |
| Streams | [actors-streams.md](actors-streams.md) |
| The client: `createClient`, `getOrCreate`, `.connect()`, `.send()` | [actors-client.md](actors-client.md) |
| The inspector: state, timers, SQL, workflow history | [actors-inspector.md](actors-inspector.md) |
| Limits and error codes | [actors-reference.md](actors-reference.md) |
| Troubleshooting | [actors-troubleshooting.md](actors-troubleshooting.md) |
| Production checklist | [actors-production.md](actors-production.md) |
| How it works | [actors-architecture.md](actors-architecture.md) |

What workerkit does not have is listed in [unsupported.md](unsupported.md#actors-features-workerkit-does-not-have).

## Quickstart (local, from zero)

You need Node 22 or later, a `workerkit` binary, a `workerd` binary (`WORKERD_BIN`, see [COMPATIBILITY.md](COMPATIBILITY.md#running-it)) and a bundler. Everything below was run with `esbuild` and a local workerd.

**1. A project with the library.** The library is plain ESM in `js/actors` of this repository. Make it importable as `@workerkit/actors` by copying or symlinking that directory into `node_modules/@workerkit/actors`:

```
mkdir hello-actors && cd hello-actors && mkdir src
mkdir -p node_modules/@workerkit
ln -s /path/to/workerkit/js/actors node_modules/@workerkit/actors
```

**2. `wrangler.toml`.** One binding named `ACTORS` and one SQLite migration for the single class `Actor`:

```toml
name = "hello-actors"
main = "dist/index.js"
compatibility_date = "2025-01-01"

[[durable_objects.bindings]]
name = "ACTORS"
class_name = "Actor"

[[migrations]]
tag = "v1"
new_sqlite_classes = ["Actor"]
```

`main` points at the bundled file (workerkit runs one bundled ES module, see [deploy.md](deploy.md)).

**3. `src/index.js`.** An actor is a definition with state and actions. `setup` returns the Durable Object class and the worker's fetch handler:

```js
import { actor, setup } from "@workerkit/actors";

const counter = actor({
  state: { count: 0 },
  actions: {
    increment(c, by = 1) {
      c.state.count += by;
      c.broadcast("count", c.state.count);
      return c.state.count;
    },
    get: (c) => c.state.count,
  },
});

const app = setup({ use: { counter } });
export const Actor = app.Actor; // the one Durable Object class that hosts every actor
export default app;             // the worker's fetch handler: routes /actors/...
```

Every action receives the actor context `c` first, then the arguments the caller passed. `c.state` is saved for you when the action ends.

**4. Bundle and serve.**

```
esbuild src/index.js --bundle --format=esm --outfile=dist/index.js
workerkit serve .
```

`workerkit serve` answers at `http://hello-actors.localhost:8787` (the wrangler `name`). If port 8787 or the gateway port 9100 is taken, pass `--listen 127.0.0.1:18787 --gateway 127.0.0.1:19787`.

**5. Call it.** With the client, which also gives you events (`client.mjs`):

```js
import { createClient } from "@workerkit/actors/client";

const client = createClient("http://hello-actors.localhost:8787");
const visits = client.counter.getOrCreate(["visits"]);

const conn = visits.connect();
conn.on("count", (n) => console.log("event: count is now", n));
await new Promise((open) => conn.onOpen(open));

console.log(await visits.increment());   // 1
console.log(await visits.increment(10)); // 11
console.log(await visits.get());         // 11
conn.close();
```

Run it with `node client.mjs`. The first run prints:

```
event: count is now 1
1
event: count is now 11
11
11
```

The count survives the worker sleeping and a restart of `workerkit serve` (state lives in the `--state` directory); run the script again and it continues from 11.

Over plain HTTP an action is a POST to `/actors/{name}/{key}/action/{action}`, where the key is a JSON array of strings, URL encoded. After the run above:

```
POST /actors/counter/%5B%22visits%22%5D/action/increment
{"args":[2]}

200 {"ok":true,"value":13}
```

## Next

The worker with one actor per feature that the other pages quote is `examples/actors-guide`; its live check is `scripts/actors-guide-check.mjs`. A chat room with a browser page is `examples/actors-chat`.

Run the guide worker and its check:

```
workerkit serve --listen 127.0.0.1:18731 --gateway 127.0.0.1:19731 --dir examples/actors-guide
node scripts/actors-guide-check.mjs
```

Each example keeps its readable source in `src/app.js` and the bundled worker in `src/index.js`.
