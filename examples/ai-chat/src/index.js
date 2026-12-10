// GET /chat?q=... -> env.AI.run text generation; /stream?q=... -> server-sent events;
// /embed?q=a,b -> embeddings. The model names are Workers AI ids; the operator maps them.
export default {
  async fetch(req, env) {
    if (new URL(req.url).pathname === "/") return new Response("ai-chat: an example dply base worker.\n\nGET /chat?q=... -> env.AI.run text generation; /stream?q=... -> server-sent events;\n/embed?q=a,b -> embeddings. The model names are Workers AI ids; the operator maps them.\n");
    const url = new URL(req.url);
    const q = url.searchParams.get("q") ?? "hello";
    if (url.pathname === "/chat") return Response.json(await env.AI.run("@cf/meta/llama-3.1-8b-instruct", { messages: [{ role: "system", content: "be brief" }, { role: "user", content: q }], max_tokens: 64 }));
    if (url.pathname === "/stream") return new Response(await env.AI.run("@cf/meta/llama-3.1-8b-instruct", { prompt: q, stream: true }), { headers: { "content-type": "text/event-stream" } });
    if (url.pathname === "/embed") return Response.json(await env.AI.run("@cf/baai/bge-base-en-v1.5", { text: q.split(",") }));
    return new Response("not found\n", { status: 404 });
  },
};
