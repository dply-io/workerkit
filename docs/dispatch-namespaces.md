# Dispatch namespaces (Workers for Platforms)

```toml
[[dispatch_namespaces]]
binding = "DISPATCHER"
namespace = "customers"
```

```js
const worker = env.DISPATCHER.get("acme");          // the worker "customers--acme"
return worker.fetch(request);                        // or an RPC method: await worker.add(1, 2)
```

A namespace is a prefix: `env.DISPATCHER.get(name)` reaches your org's worker named `<namespace>--<name>`. You deploy the customers' workers through the ordinary deploy API under those names (`customers--acme`), so deploys, secrets, logs, bindings and sleep/wake all work as for any worker. Customer workers sleep until the dispatcher calls them and wake on demand.

Rules: the target must belong to the same org as the dispatcher (a name that exists only in another org answers like a missing one); `name` is `a-z0-9-` and cannot contain `--`; a missing worker makes `fetch` throw `Worker not found.`

Differences: namespaces are created by deploying workers with the prefix (no namespace API, no namespace-level quotas or per-script tags); `get(name, args, options)` ignores `args` and `options` (`limits`, `outbound` workers, `cf` settings): per-customer limits come from each customer worker's own size and the pod limits; user workers are not isolated from each other any less than separate workers are (each runs in its own process).

Sample: `examples/dispatch/{platform,acme,bob}`, `sh scripts/try-dispatch.sh`. Tests: `WORKERD_BIN=... go test ./gateway` (fetch, RPC, missing worker, another org's worker, `--` in a name).
