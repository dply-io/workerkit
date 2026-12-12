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
