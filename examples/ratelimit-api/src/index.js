// GET /?key=alice -> 200 until the key's third request in the window, then 429.
export default {
  async fetch(req, env) {
    // a browser navigating to / gets the demo page; any other client (curl, fetch) gets the API
    if (req.method === "GET" && new URL(req.url).pathname === "/" && (req.headers.get("accept") ?? "").includes("text/html")) return env.ASSETS.fetch(req);
    const key = new URL(req.url).searchParams.get("key") ?? req.headers.get("cf-connecting-ip") ?? "anonymous";
    const { success } = await env.LIMITER.limit({ key });
    return success ? new Response(`ok for ${key}\n`) : new Response(`rate limited: ${key}\n`, { status: 429 });
  },
};
