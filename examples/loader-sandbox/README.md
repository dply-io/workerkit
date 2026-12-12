# loader-sandbox

The Worker Loader in its smallest form: the worker holds two tiny scripts as strings, loads one into its own isolate with no network and returns what it answers. The scripts are fixed, so nothing a visitor sends is ever run (unlike `loader-and-stubs`, which also uses `unsafe_eval`). Go, Rust and PHP twins: `go-loader`, `rust-loader`, `php-bindings/php/loader.php`.

## Uses

Worker Loader `LOADER`.

## Run it locally

```
workerkit dev workers/examples/loader-sandbox
```

Then `GET /hello` -> `hello from a sandbox`, and `GET /net` -> `blocked: This worker is not permitted to access the internet ...` (header `X-Worker: loader-sandbox`, or the host `loader-sandbox.localhost`).

## Deploy it

```
DPLY_TOKEN=... workerkit deploy workers/examples/loader-sandbox
```

## Not covered

The loaded code gets no bindings. Pass `env` in the loader callback to give it some.
