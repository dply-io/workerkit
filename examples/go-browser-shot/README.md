# go-browser-shot

The Browser binding from Go: a Chrome DevTools Protocol client over a WebSocket, reading the title and a screenshot. Same API as [browser-shot](../browser-shot), in Go with the [`worker`](../../sdk/go/worker) SDK (standard toolchain, standard library only).

## Uses

browser `BROWSER`.

## Build and run locally

```
workers/examples/go-browser-shot/build.sh        # .dist/go.wasm + .dist/worker.js (Go 1.24+)
workerkit dev workers/examples/go-browser-shot
```

Then `GET / ; GET /?url=https://example.com&image=1` with the header `X-Worker: go-browser-shot` (or the host name `go-browser-shot.localhost`).

## Deploy it

```
workers/examples/go-browser-shot/build.sh && DPLY_TOKEN=... workerkit deploy workers/examples/go-browser-shot
```

`workerkit deploy` sends the `.wasm` next to `main` as a precompiled module.

## Notes

Needs a browser: `BROWSER_CDP_URL=http://127.0.0.1:9222 BROWSER_ALLOW_SHARED=1` with a headless Chrome (see browser-shot).
