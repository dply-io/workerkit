// PUT /f/<key> (body), GET /f/<key> (Range works), HEAD /f/<key>, DELETE /f/<key>,
// GET /list?prefix=&delimiter=&cursor=, POST /multipart/<key> (a 5 MiB part + a tail)
export default {
  async fetch(req, env) {
    if (new URL(req.url).pathname === "/") return new Response("r2-files: an example dply base worker.\n\nPUT /f/<key> (body), GET /f/<key> (Range works), HEAD /f/<key>, DELETE /f/<key>,\nGET /list?prefix=&delimiter=&cursor=, POST /multipart/<key> (a 5 MiB part + a tail)\n");
    const url = new URL(req.url);
    const key = decodeURIComponent(url.pathname.split("/").slice(2).join("/"));
    if (url.pathname.startsWith("/f/")) {
      if (req.method === "PUT") {
        const o = await env.FILES.put(key, req.body, {
          httpMetadata: { contentType: req.headers.get("content-type") ?? "application/octet-stream" },
          customMetadata: { by: "r2-files" },
        });
        return Response.json({ key: o.key, size: o.size, etag: o.etag });
      }
      if (req.method === "HEAD") {
        const o = await env.FILES.head(key);
        return o ? new Response(null, { headers: { "content-length": String(o.size), etag: o.httpEtag } }) : new Response(null, { status: 404 });
      }
      if (req.method === "GET") {
        const o = await env.FILES.get(key, { range: req.headers });
        if (!o) return new Response("not found\n", { status: 404 });
        const h = new Headers();
        o.writeHttpMetadata(h);
        h.set("etag", o.httpEtag);
        return new Response(o.body, { headers: h, status: req.headers.has("range") ? 206 : 200 });
      }
      if (req.method === "DELETE") {
        await env.FILES.delete(key);
        return new Response("deleted\n");
      }
    }
    if (url.pathname === "/list") {
      const l = await env.FILES.list({
        prefix: url.searchParams.get("prefix") ?? undefined,
        delimiter: url.searchParams.get("delimiter") ?? undefined,
        cursor: url.searchParams.get("cursor") ?? undefined,
        limit: 2,
      });
      return Response.json({ keys: l.objects.map((o) => o.key), prefixes: l.delimitedPrefixes, truncated: l.truncated, cursor: l.cursor });
    }
    if (url.pathname.startsWith("/multipart/") && req.method === "POST") {
      const up = await env.FILES.createMultipartUpload(key);
      const p1 = await up.uploadPart(1, new Uint8Array(5 * 1024 * 1024).fill(97));
      const p2 = await up.uploadPart(2, new TextEncoder().encode("tail"));
      const o = await up.complete([p1, p2]);
      return Response.json({ size: o.size, etag: o.etag });
    }
    return new Response("not found\n", { status: 404 });
  },
};
