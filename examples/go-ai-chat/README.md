# go-ai-chat

Workers AI from Go: text generation, a streamed answer (buffered) and embeddings. Same API as [ai-chat](../ai-chat), in Go with the [`worker`](../../sdk/go/worker) SDK (standard toolchain, standard library only).

## Uses

AI binding `AI`.

## Build and run locally

```
workers/examples/go-ai-chat/build.sh        # .dist/go.wasm + .dist/worker.js (Go 1.24+)
workerkit dev workers/examples/go-ai-chat
```

Then `GET /chat?q=hi ; /stream?q=hi ; /embed?q=a,b` with the header `X-Worker: go-ai-chat` (or the host name `go-ai-chat.localhost`).

## Deploy it

```
workers/examples/go-ai-chat/build.sh && DPLY_TOKEN=... workerkit deploy workers/examples/go-ai-chat
```

`workerkit deploy` sends the `.wasm` next to `main` as a precompiled module.

## Notes

Needs a model backend (`AI_BASE_URL`, `AI_API_KEY`, see scripts/try-ai.sh and scripts/fake-openai.py). A streaming answer is read to the end before it is sent.
