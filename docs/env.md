# Variables, secrets and version metadata

```toml
[vars]
GREETING = "hello"          # strings, numbers and booleans become text bindings

[version_metadata]
binding = "VERSION"         # env.VERSION = {id, tag, timestamp}
```

**Secrets** are text bindings too, set outside the wrangler file and write-only: `PUT /workers/<name>/secrets/<KEY>` (see the API below) or, locally, a `.dev.vars` file next to `wrangler.toml` (`KEY=value` lines). They are encrypted at rest with AES-256-GCM (`WORKERS_SECRET_KEY`, a base64 32-byte key; locally a key file is created beside the data), never returned by any route (listings show names), and only written into the worker's generated config, which is mode 0600 and removed as soon as workerd has loaded it. Changing a secret restarts the worker, so the next request sees the new value. Names are letters, digits and `_`; values up to 5 KiB.

**Version metadata**: `id` is a hash of the deployed files (first 8 bytes, hex), `timestamp` the deploy time (RFC 3339), `tag` is empty (no tags yet).

Samples: `examples/env-secrets` (`sh scripts/try-env.sh`), `kv-counter` (vars). Tests: `go test ./workersaas` with `WORKERD_BIN` set covers secrets end to end, including that no listing leaks a value.
