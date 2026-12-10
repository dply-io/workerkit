// Files in ./public are served by the host without waking this worker; everything else
// lands here. /api/hello answers itself, /from-assets shows env.ASSETS.fetch().
export default {
  async fetch(req, env) {
    const url = new URL(req.url);
    if (url.pathname === "/api/hello") return Response.json({ hello: "from the worker" });
    if (url.pathname === "/from-assets") {
      const res = await env.ASSETS.fetch(new Request(new URL("/about", url)));
      return new Response(`the worker fetched /about from its assets: ${(await res.text()).trim()}\n`);
    }
    return new Response("worker: not found\n", { status: 404 });
  },
};
