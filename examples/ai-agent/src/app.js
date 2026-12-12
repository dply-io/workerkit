// An AI agent as an actor: one actor per agent key, its conversation and notes in SQLite, tool calling in a loop.
// Bundle with: node workers/js/bundle.mjs ai-agent   (writes src/index.js, which is what deploys)
//   POST /actors/agent/<key>/action/ask {"args":["add 2 and 40, then remember it"]}  -> {ok, value: {answer, steps}}
//   POST /actors/agent/<key>/action/history                                         -> the conversation so far
// Needs the [ai] binding: any OpenAI-compatible endpoint behind it (AI_BASE_URL, AI_API_KEY, AI_MODEL_MAP on the engine).
// Every request needs "Authorization: Bearer <AGENT_TOKEN>" (set it in .dev.vars or as a secret);
// without AGENT_TOKEN the agent refuses all calls, so nobody spends your model budget or reads history.
// Tools: add(a, b), remember(note), recall(). Add yours to `tools` below; the loop stops after 5 rounds.
import { actor, setup } from "@workerkit/actors";

const MODEL = "@cf/meta/llama-3.1-8b-instruct";

const tools = {
  add: {
    description: "Add two numbers.",
    parameters: { type: "object", properties: { a: { type: "number" }, b: { type: "number" } }, required: ["a", "b"] },
    run: (c, { a, b }) => ({ sum: Number(a) + Number(b) }),
  },
  remember: {
    description: "Save a note for later.",
    parameters: { type: "object", properties: { note: { type: "string" } }, required: ["note"] },
    run: (c, { note }) => { c.db.execute("INSERT INTO notes (note) VALUES (?)", String(note).slice(0, 500)); return { saved: true }; },
  },
  recall: {
    description: "List the saved notes.",
    parameters: { type: "object", properties: {} },
    run: (c) => ({ notes: c.db.execute("SELECT note FROM notes ORDER BY id").map((r) => r.note) }),
  },
};
const specs = Object.entries(tools).map(([name, t]) => ({ type: "function", function: { name, description: t.description, parameters: t.parameters } }));

// OpenAI shape {id, function: {name, arguments: "<json>"}} or Workers AI's {name, arguments}
const parseCall = (tc, i) => {
  const f = tc.function ?? tc;
  let args = f.arguments ?? {};
  if (typeof args === "string") try { args = JSON.parse(args || "{}"); } catch { args = {}; }
  return { id: tc.id ?? `call_${i}`, name: f.name, args };
};

const agent = actor({
  onMigrate: (c) => {
    c.sql.exec("CREATE TABLE IF NOT EXISTS messages (id INTEGER PRIMARY KEY, msg TEXT)");
    c.sql.exec("CREATE TABLE IF NOT EXISTS notes (id INTEGER PRIMARY KEY, note TEXT)");
  },
  actions: {
    ask: async (c, text) => {
      const save = (m) => c.db.execute("INSERT INTO messages (msg) VALUES (?)", JSON.stringify(m));
      const messages = [{ role: "system", content: "You are a brief assistant with tools. Use them when they help." },
        ...c.db.execute("SELECT msg FROM messages ORDER BY id").map((r) => JSON.parse(r.msg))];
      const turn = { role: "user", content: String(text).slice(0, 2000) };
      messages.push(turn); save(turn);
      const steps = [];
      for (let round = 0; round < 5; round++) {
        const out = await c.env.AI.run(c.env.AGENT_MODEL ?? MODEL, { messages, tools: specs, max_tokens: 256 });
        const calls = (out.tool_calls ?? []).map(parseCall);
        if (!calls.length) { const m = { role: "assistant", content: out.response ?? "" }; save(m); return { answer: m.content, steps }; }
        const m = { role: "assistant", content: out.response ?? "", tool_calls: calls.map((k) => ({ id: k.id, type: "function", function: { name: k.name, arguments: JSON.stringify(k.args) } })) };
        messages.push(m); save(m);
        for (const k of calls) {
          const t = tools[k.name];
          const result = t ? await t.run(c, k.args) : { error: `no tool ${k.name}` };
          steps.push({ tool: k.name, args: k.args, result });
          const r = { role: "tool", tool_call_id: k.id, content: JSON.stringify(result) };
          messages.push(r); save(r);
        }
      }
      return { answer: "(stopped after 5 rounds)", steps };
    },
    history: (c) => c.db.execute("SELECT msg FROM messages ORDER BY id").map((r) => JSON.parse(r.msg)),
  },
});

const app = setup({
  use: { agent },
  fetch: (request) => new URL(request.url).pathname === "/" ? new Response("ai-agent: see the comments in app.js\n") : new Response("not found\n", { status: 404 }),
});

export const Actor = app.Actor;
export default {
  fetch(request, env, ctx) {
    if (!env.AGENT_TOKEN || request.headers.get("Authorization") !== `Bearer ${env.AGENT_TOKEN}`) {
      return new Response("unauthorized\n", { status: 401 });
    }
    return app.fetch(request, env, ctx);
  },
};
