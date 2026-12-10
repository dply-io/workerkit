// PUT /notes/<id> (body = text), GET /notes/<id>, DELETE /notes/<id>, GET /notes?prefix=a&cursor=...
export default {
  async fetch(req, env) {
    if (new URL(req.url).pathname === "/") return new Response("kv-notes: an example dply base worker.\n\nPUT /notes/<id> (body = text), GET /notes/<id>, DELETE /notes/<id>, GET /notes?prefix=a&cursor=...\n");
    const url = new URL(req.url);
    const id = url.pathname.match(/^\/notes\/(.+)$/)?.[1];
    if (id && req.method === "PUT") {
      await env.NOTES.put(id, await req.text(), { metadata: { at: Date.now() }, expirationTtl: 3600 });
      return new Response("ok\n");
    }
    if (id && req.method === "GET") {
      const { value, metadata } = await env.NOTES.getWithMetadata(id);
      return value === null ? new Response("not found\n", { status: 404 }) : Response.json({ value, metadata });
    }
    if (id && req.method === "DELETE") {
      await env.NOTES.delete(id);
      return new Response("ok\n");
    }
    if (url.pathname === "/notes") {
      const list = await env.NOTES.list({ prefix: url.searchParams.get("prefix") ?? "", cursor: url.searchParams.get("cursor") ?? undefined, limit: 2 });
      return Response.json(list);
    }
    return new Response("not found\n", { status: 404 });
  },
};
