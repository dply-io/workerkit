# Workers AI

```toml
[ai]
binding = "AI"
```

`env.AI.run(model, inputs, options)`:

- **Text generation**: `inputs` with `prompt` (and optional `system`) or `messages`, plus `max_tokens`, `temperature`, `top_p`, `seed`, `stop`, `tools`, `response_format`. The answer is `{response, usage, tool_calls?}`. With `stream: true` it returns a `ReadableStream` of server-sent events (`data: {"response":"..."}`, ending `data: [DONE]`), as Workers AI does.
- **Embeddings**: `inputs` with `text` (a string or an array). The answer is `{shape: [n, dim], data: [[...]]}`.
- Every other task (image generation, speech, translation, classification, vision) throws "not supported on dply base". `AI.gateway()` and AI Search throw too.

Backing: any OpenAI-compatible endpoint (`/v1/chat/completions`, `/v1/embeddings`): OpenAI, vLLM, Ollama, llama.cpp server, OpenRouter. The operator configures it on the engine, so workers never see the URL or the key:

| Variable | Meaning |
|---|---|
| `AI_BASE_URL` | the endpoint without `/v1`; unset = the binding throws "Workers AI is not configured" |
| `AI_API_KEY` | bearer key for the upstream (put it in a Kubernetes Secret, never in the repo) |
| `AI_MODEL_MAP` | JSON mapping Workers AI model ids to upstream model names; `"*"` is the default for text generation |
| `AI_EMBEDDING_MODEL` | upstream model for any embedding request without an entry in the map |

Errors: when the upstream fails, the worker gets `AI upstream answered <status>` and, if the upstream names one as a short token, its error type (`(rate_limit_exceeded)`); the upstream's message and body, its URL and transport errors go to the engine's log with the key redacted, never to the worker.

Differences: there is no per-tenant metering or limit yet (W6 adds token meters from the `usage` the upstream returns); the model catalog (`AI.models()`) is empty; options such as `raw` and `returnRawResponse` are ignored.

Sample: `examples/ai-chat`, `sh scripts/try-ai.sh` (against `scripts/fake-openai.py`, a stdlib stand-in; point `AI_BASE_URL` at a real endpoint to use one). Tests: `go test ./ai`.
