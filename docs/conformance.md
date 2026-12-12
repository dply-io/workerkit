# Conformance runner

```
node scripts/conformance.mjs [example ...]
```

Starts a fresh `workerkit serve` for each case (own state directory and ports), runs that example's check, and prints a table:

```
PASS  hello-actor        0.8s
PASS  multi-worker       2.9s
...
12/12 passed
```

Exit code 1 when a case fails, with the last log lines of the failed server. Needs Go, Node 22 or newer and a workerd (`WORKERD_BIN`, or `workerd` on `PATH`). No dependencies; the checks use Node's `fetch` and WebSocket and the actors client from `js/actors/client.js`. The `ai-agent` case starts a fake OpenAI-compatible server inside the script.

Covered: hello-actor, realtime-cursors, ai-agent, multi-worker, actors-chat, actors-workflow, do-counter, kv-notes, services, dispatch, queue-jobs, workflow-demo. Not covered: examples that need an external server (`d1-users` needs SQLD, `r2-files` an S3 endpoint, `hyperdrive-pg` Postgres, `send-email` SMTP, `browser-shot` Chrome). To add a case, append a row to `cases` in the script.

This checks that the examples work on workerkit. It does not compare behavior with Cloudflare.

## What a case does

Each case is a row in the `cases` list in `scripts/conformance.mjs`: an example name, the folder or folders to serve, the worker to call, any backend it needs, and a check function. For every case the runner:

1. starts `workerkit serve` with its own state directory and its own pair of ports,
2. waits until the first worker answers on `127.0.0.1`,
3. runs the check with a small client (`get`, `post`, `json`, and `actors()` for the actors client),
4. stops the server and prints `PASS` or `FAIL` with the time.

A check fails by throwing: Node's `assert` is enough. A failed case prints its reason on one line and the last lines of the server's log.

## Run some, not all

Give example names to run only those:

```
node scripts/conformance.mjs hello-actor kv-notes multi-worker
```

An unknown name prints the list of names the script has and exits with code 2.

## Optional cases

Some cases need a tool that may not be installed, and are skipped, not failed:

- `go-*` cases build their WebAssembly first, with `build.sh` in the example. They need Go.
- `rust-*` cases need `rustup` with the `wasm32-unknown-unknown` target and `cargo install worker-build`. Without them the runner prints `SKIP  rust-*` and carries on.
- Cases that need a backend start one when they can: a headless Chrome for browser rendering, for example. If it is not installed the case is skipped.
- Cases that need an external server you run yourself (`d1-users` with SQLD, `r2-files` with an S3 endpoint, `hyperdrive-pg` with Postgres, `send-email` with SMTP) are not in the default list.

## Add a case

Append a row to `cases`. A minimal one:

```js
["my-example", ["my-example"], "my-example", {}, async (c) => {
  assert.match((await c.get("/")).text, /hello/);
}],
```

Keep the check to the behavior the example exists to show: one write and one read, or one call and its reply. Checks that depend on timing should wait with the runner's `until` helper, not sleep.

## What it proves

A green run means the examples work on workerkit, with the bindings you have installed. It does not compare behavior with Cloudflare. Use it before you release a workerkit build or after changing a binding: it catches a binding that stops answering. For the differences from Cloudflare that are known and accepted, see [compare.md](compare.md).
