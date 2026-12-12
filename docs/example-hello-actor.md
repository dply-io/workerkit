# Example: hello-actor

The smallest actor: a greeting log per key, in SQLite, called over RPC. `examples/hello-actor` (source `src/app.js`, bundled to `src/index.js` by `node js/bundle.mjs hello-actor`).

```
workerkit dev examples/hello-actor
```

```js
import { createClient } from "./js/actors/client.js";
const hello = createClient("http://127.0.0.1:8787", { fetch: (u, i) => fetch(u, { ...i, headers: { ...i?.headers, "x-worker": "hello-actor" } }) }).hello.getOrCreate(["ann"]);
await hello.greet("ann");   // { n: 1, message: "hello, ann" }
await hello.history();      // [{ id: 1, message: "hello, ann" }]
```

Or over HTTP: `POST /actors/hello/%5B%22ann%22%5D/action/greet` with `{"args":["ann"]}`. Checked by `node scripts/conformance.mjs hello-actor`. Library reference: `js/README.md`.

The example serves a designed demo page at `/` (`public/index.html`, a static asset) that lets you use it and shows each raw request and response; see its `README.md`.

## The whole worker

`wrangler.toml` binds one Durable Object class and gives it SQLite storage. `[assets]` serves the demo page.

```toml
name = "hello-actor"
main = "src/index.js"
compatibility_date = "2025-01-01"

[[durable_objects.bindings]]
name = "ACTORS"
class_name = "Actor"

[[migrations]]
tag = "v1"
new_sqlite_classes = ["Actor"]

[assets]
directory = "./public"
```

The actor itself is twenty lines. `onMigrate` makes the table when an object first starts, and each action gets the actor context `c`. `c.db.execute` runs a statement against the object's own SQLite database:

```js
import { actor, setup } from "@workerkit/actors";

const hello = actor({
  onMigrate: (c) => c.sql.exec("CREATE TABLE IF NOT EXISTS greetings (id INTEGER PRIMARY KEY, message TEXT)"),
  actions: {
    greet: (c, who = "world") => {
      const message = `hello, ${String(who).slice(0, 40)}`;
      const { id } = c.db.execute("INSERT INTO greetings (message) VALUES (?) RETURNING id", message)[0];
      return { n: id, message };
    },
    history: (c) => c.db.execute("SELECT id, message FROM greetings ORDER BY id"),
  },
});

const app = setup({ use: { hello }, fetch: () => new Response("not found\n", { status: 404 }) });
export const Actor = app.Actor;
export default app;
```

## What to notice

- **One object per key.** `getOrCreate(["ann"])` and `getOrCreate(["bob"])` are two objects with two separate databases. A key is an array, so `["team", 7]` works too.
- **State is private and durable.** The history survives the worker sleeping and waking. Nothing outside the actor can read its tables.
- **Actions are the API.** Anything in `actions` can be called through the client or over HTTP. Names that start with `__` are reserved for the runtime.
- **The bundle is what deploys.** `src/app.js` is the source, and `node js/bundle.mjs hello-actor` writes `src/index.js`, the single module `main` points at.

## Run it on the hosted service

The same example runs on dply base. Hit it from here:

```sh
curl -s -X POST "https://demo-hello-actor.workers.base.dply.io/actors/hello/%5B%22demo%22%5D/action/greet" -d '{"args":["ann"]}'
```

Or open [the demo](https://base.dply.io/demos). To run your own copy, `workerkit deploy examples/hello-actor` (see [deploy.md](deploy.md)).

## Next

[actors.md](actors.md) is the full guide, [actors-state.md](actors-state.md) covers state and SQLite, [actors-client.md](actors-client.md) the client, and [example-realtime-cursors.md](example-realtime-cursors.md) adds WebSockets.
