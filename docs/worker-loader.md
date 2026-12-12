# Worker Loader and unsafe_eval

```toml
[[worker_loaders]]
binding = "LOADER"

[unsafe_eval]
binding = "UNSAFE_EVAL"
```

**Worker Loader** is workerd's own dynamic loading: `env.LOADER.get(name, () => ({ compatibilityDate, mainModule, modules: {...}, env, globalOutbound }))` returns a worker built from code you hand it at runtime, and `getEntrypoint()` gives its `fetch`. The loader caches workers by name (the id is scoped to your worker, so another worker's names do not collide) and unloads idle ones. Loaded code runs in its own isolate inside your worker's process and pod, with only the bindings you pass it; pass `globalOutbound: null` to cut its network. It shares your worker's CPU and memory and does not wake anything else.

**unsafe_eval** is workerd's `UnsafeEval` binding: `env.UNSAFE_EVAL.eval(code)` and `.newFunction(...)`, for libraries that need dynamic code generation inside your own worker.

Neither crosses a tenant boundary: they run inside the tenant's own pod under the pod's limits.

PHP reaches the Loader through the bridge with no env and no network (see `sdk-php-bindings.md`). Demo in each language: `loader-sandbox` (JS), `go-loader`, `rust-loader`, `php-bindings/php/loader.php`: all load fixed scripts, one answers `hello from a sandbox`, one tries `fetch()` and is blocked.

Sample: `examples/loader-and-stubs`, `sh scripts/try-loader.sh`. Tests: `go test ./config ./workerd` (parsing and the generated config).
