# loader-and-stubs

Runtime-loaded code and honest stubs. The Worker Loader runs code given as a string in its own isolate with no network; `unsafe_eval` allows `eval()`. Vectorize and Images are not in dply base: the config deploys and the worker starts, and using them fails with a clear 501.

Open the page at `/` and press the buttons. Every button makes a real request to the worker's API and shows the request and the raw response in the panel at the bottom.

## Uses

- `[[worker_loaders]]` (`LOADER`)
- `[unsafe_eval]` (`UNSAFE_EVAL`)
- `[[vectorize]]` and `[images]` stubs
- `[assets]` with `run_worker_first = true`: a browser gets the page at `/`, any other client gets the API

## Run it locally

```
workerkit dev workers/examples/loader-and-stubs
```
Open http://loader-and-stubs.localhost:8787/ . Without a browser, send `X-Worker: loader-and-stubs` to `http://127.0.0.1:8787/`.

Needs a `workerd` binary: `WORKERD_BIN=/path/to/workerd`, or `workerd` on `PATH`.

## Deploy it

```
DPLY_TOKEN=<api token> workerkit deploy --example loader-and-stubs --name my-loader-and-stubs
```

Or deploy your own copy with `workerkit deploy workers/examples/loader-and-stubs` (a multi-worker example deploys with `--example`), or self-host the engine: [docs/workers/self-host.md](../../../docs/workers/self-host.md).

## API

| Request | Answer |
|---|---|
| `GET /` (not from a browser navigation) | `loaded fine: the stubs only fail when used` |
| `GET /run?x=21` | `42`, computed by a worker loaded from a string |
| `GET /eval` | `42` |
| `GET /vectors` | 501 `Vectorize is not supported on dply base` |
| `GET /images` | 501 `Images is not supported on dply base` |

## Not covered

Loaded workers get no bindings and no network here. See [docs/workers/worker-loader.md](../../../docs/workers/worker-loader.md).
