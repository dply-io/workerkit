# Example: ai-agent

An AI agent as an actor: one actor per key, its conversation and notes in SQLite, tool calling in a loop (at most 5 rounds) through the [`ai` binding](ai.md). `examples/ai-agent`. Tools: `add`, `remember`, `recall`; add yours to `tools` in `src/app.js`.

The engine needs an OpenAI-compatible endpoint (`AI_BASE_URL`, `AI_API_KEY`, `AI_MODEL_MAP`, see [ai.md](ai.md)); the model must support `tools`.

Every call needs `Authorization: Bearer <AGENT_TOKEN>`. Set `AGENT_TOKEN` in `.dev.vars` (or as a secret when deployed); without it the agent refuses every request, so nobody can spend your model budget or read the conversation.

```
echo "AGENT_TOKEN=$(openssl rand -hex 16)" > examples/ai-agent/.dev.vars
AI_BASE_URL=http://localhost:11434 AI_API_KEY=x AI_MODEL_MAP='{"*":"llama3.1"}' workerkit dev examples/ai-agent
# POST /actors/agent/%5B%22ann%22%5D/action/ask  (Authorization: Bearer <AGENT_TOKEN>)  {"args":["add 2 and 40, then remember it"]}
#   -> {"ok":true,"value":{"answer":"...","steps":[{"tool":"add",...},{"tool":"remember",...}]}}
```

Tool calls are read in the OpenAI shape (`function.name`, JSON-string `arguments`) or Workers AI's (`name`, object `arguments`). The conformance check (`node scripts/conformance.mjs ai-agent`) runs against a fake endpoint that asks for `add`, then `remember`, then answers. Not covered: streaming answers and a model that returns malformed arguments (those become `{}`).

The example serves a designed demo page at `/` (`public/index.html`, a static asset) that lets you use it and shows each raw request and response; see its `README.md`.
