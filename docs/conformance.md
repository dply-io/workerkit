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
