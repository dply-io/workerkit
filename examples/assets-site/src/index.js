// Files in ./public are served by the host without waking this worker; everything else
// lands here. /api/hello answers itself, /from-assets shows env.ASSETS.fetch().
export default {
  async fetch(req, env) {
    const url = new URL(req.url);
    if (url.pathname === "/api/hello") return Response.json({ hello: "from the worker" });
    if (url.pathname === "/from-assets") {
      const res = await env.ASSETS.fetch(new Request(new URL("/about", url)));
      const html = await res.text();
      const title = html.match(/<title>(.*?)<\/title>/)?.[1] ?? "";
      return new Response(`the worker fetched /about from its assets: ${res.status}, ${html.length} bytes, title "${title}"\n`);
    }
    return new Response("worker: not found\n", { status: 404 });
  },
};
