// GET /eval -> unsafe_eval; GET /run?x=21 -> a worker loaded from a string at runtime; GET /vectors -> the Vectorize stub throws.
export default {
  async fetch(req, env) {
    // a browser navigating to / gets the demo page; any other client (curl, fetch) gets the API
    if (req.method === "GET" && new URL(req.url).pathname === "/" && (req.headers.get("accept") ?? "").includes("text/html")) return env.ASSETS.fetch(req);
    const url = new URL(req.url);
    if (url.pathname === "/run") {
      const worker = env.LOADER.get("doubler-v1", () => ({
        compatibilityDate: "2025-01-01",
        mainModule: "main.js",
        modules: { "main.js": "export default { fetch(req) { return new Response(String(Number(new URL(req.url).searchParams.get('x')) * 2)); } }" },
        globalOutbound: null, // the loaded code gets no network
      }));
      return worker.getEntrypoint().fetch(req);
    }
    if (url.pathname === "/eval") return new Response(String(env.UNSAFE_EVAL.eval("6 * 7")) + "\n");
    if (url.pathname === "/vectors") {
      try {
        await env.VECTORS.query([0.1, 0.2], { topK: 3 });
      } catch (e) {
        return new Response(`${e.message}\n`, { status: 501 });
      }
    }
    if (url.pathname === "/images") {
      try {
        env.IMAGES.info(new ReadableStream());
      } catch (e) {
        return new Response(`${e.message}\n`, { status: 501 });
      }
    }
    return new Response("loaded fine: the stubs only fail when used\n");
  },
};
