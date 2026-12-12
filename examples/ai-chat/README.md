# ai-chat

Talk to a model three ways: a one-shot chat completion, a streamed answer that arrives word by word, and embeddings (a vector per comma-separated phrase). The page has one prompt box and a button for each, and shows the result plus the raw request and response (the streamed events appear as they arrive).

Open it at `/` and use it: every button calls the example's real API, and the Wire panel shows the request that was made and the raw response.

## What it uses

The `[ai]` binding only (`env.AI.run`). The model names are Workers AI ids; the operator maps them onto an OpenAI-compatible endpoint with `AI_BASE_URL`, `AI_API_KEY`, `AI_MODEL_MAP` and, for embeddings, `AI_EMBEDDING_MODEL`. Plain JS worker (`src/index.js`); the page is `public/index.html`.

## Run it locally

```
export WORKERD_BIN=/path/to/workerd      # or have workerd on PATH
workerkit dev workers/examples/ai-chat
# then open http://ai-chat.localhost:8787/   (or send the header  X-Worker: ai-chat  to http://127.0.0.1:8787/)
```

`workerkit dev` serves on `127.0.0.1:8787` by default (`--listen` changes it) and keeps state in `./.workerkit`. See `docs/workers/dev.md`.

Give the engine an endpoint, for example `AI_BASE_URL=http://localhost:11434 AI_API_KEY=x AI_MODEL_MAP='{"*":"llama3.1"}' AI_EMBEDDING_MODEL=nomic-embed-text workerkit dev workers/examples/ai-chat`. `workers/scripts/fake-openai.py` is a stand-in server for trying it offline.

## Deploy it

```
export DPLY_TOKEN=...                      # a dply base token
workerkit deploy workers/examples/ai-chat
```

Or self-host the engine and deploy to it ( `docs/workers/deploy.md`, `docs/workers/self-host.md` ). The worker script is already bundled in `src/index.js`.

## API

- `GET /chat?q=hello`
```
-> {"response":"...","usage":{"total_tokens":2}}
```
- `GET /stream?q=hello`
```
-> text/event-stream: data: {"response":"..."} ... data: [DONE]
```
- `GET /embed?q=a,bb`
```
-> {"data":[[0.1,0.5,0.25],[0.2,0.5,0.25]],"shape":[2,3]}
```

## Not covered

Needs a real AI endpoint to give real answers: without one the buttons show a "needs an OpenAI-compatible endpoint" message. No conversation memory (see ai-agent for that).
