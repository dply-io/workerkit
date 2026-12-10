// GET /slow?n=1 -> a "slow origin" response cached for 60 s in caches.default;
// GET /named -> the same through caches.open("mine"); DELETE /slow?n=1 -> cache.delete.
let originCalls = 0; // lives as long as the worker process stays awake

export default {
  async fetch(req, env, ctx) {
    const url = new URL(req.url);
    const cache = url.pathname === "/named" ? await caches.open("mine") : caches.default;
    if (req.method === "DELETE") return new Response(String(await cache.delete(new Request(url.origin + "/slow" + url.search))));
    const key = new Request(url.origin + "/slow" + url.search);
    const hit = await cache.match(key);
    if (hit) return new Response(await hit.text(), { headers: { "x-source": "cache", "x-origin-calls": String(originCalls) } });
    originCalls++;
    const res = new Response(`computed n=${url.searchParams.get("n")} at ${new Date().toISOString()}\n`, { headers: { "cache-control": "public, max-age=60" } });
    ctx.waitUntil(cache.put(key, res.clone()));
    return new Response(await res.text(), { headers: { "x-source": "origin", "x-origin-calls": String(originCalls) } });
  },
};
