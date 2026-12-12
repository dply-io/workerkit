# ai-agent

An AI agent as an actor. Each agent key is one actor holding its whole conversation and a notepad in SQLite. When you ask something it calls the model, runs the tools the model asks for (`add`, `remember`, `recall`), feeds the results back and repeats up to five rounds before answering. The page shows the conversation, each tool call with its result, and the raw request.

Open it at `/` and use it: every button calls the example's real API, and the Wire panel shows the request that was made and the raw response.

## What it uses

`@workerkit/actors` and the `[ai]` binding (any OpenAI-compatible endpoint with tool calling, configured on the engine: `AI_BASE_URL`, `AI_API_KEY`, `AI_MODEL_MAP`). **Every request needs `Authorization: Bearer <AGENT_TOKEN>`**; without `AGENT_TOKEN` the agent refuses everything. The page itself is a static asset and loads without the token; you type the token into the page, which keeps it in `sessionStorage` only and never stores it in the files. Bundle with `node workers/js/bundle.mjs ai-agent`.

## Run it locally

```
export WORKERD_BIN=/path/to/workerd      # or have workerd on PATH
workerkit dev workers/examples/ai-agent
# then open http://ai-agent.localhost:8787/   (or send the header  X-Worker: ai-agent  to http://127.0.0.1:8787/)
```

`workerkit dev` serves on `127.0.0.1:8787` by default (`--listen` changes it) and keeps state in `./.workerkit`. See `docs/workers/dev.md`.

Set a token first: `echo "AGENT_TOKEN=$(openssl rand -hex 16)" > workers/examples/ai-agent/.dev.vars` (the file is not served and must not be committed), and give the engine an endpoint: `AI_BASE_URL=http://localhost:11434 AI_API_KEY=x AI_MODEL_MAP='{"*":"llama3.1"}' workerkit dev workers/examples/ai-agent`. Paste the token into the page.

## Deploy it

```
export DPLY_TOKEN=...                      # a dply base token
workerkit deploy workers/examples/ai-agent
```

Or self-host the engine and deploy to it ( `docs/workers/deploy.md`, `docs/workers/self-host.md` ). The worker script is already bundled in `src/index.js`.

## API

- `POST /actors/agent/%5B%22ann%22%5D/action/ask`
```
{"args":["add 2 and 40, then remember it"]}   (Authorization: Bearer <AGENT_TOKEN>)
-> {"ok":true,"value":{"answer":"...","steps":[{"tool":"add","args":{"a":2,"b":40},"result":{"sum":42}},{"tool":"remember","args":{"note":"..."},"result":{"saved":true}}]}}
```
- `POST /actors/agent/%5B%22ann%22%5D/action/history`
```
{"args":[]}   (same header)
-> {"ok":true,"value":[{"role":"user","content":"..."},...]}
```

## Not covered

No streaming of the answer, no per-token spending limit beyond the five-round cap, and a model that returns malformed tool arguments gets `{}`. Without a configured AI endpoint the page shows a "needs an AI endpoint" message when asking.
