// GET /?key=alice -> 200 until the key's third request in the window, then 429.
export default {
  async fetch(req, env) {
    const key = new URL(req.url).searchParams.get("key") ?? req.headers.get("cf-connecting-ip") ?? "anonymous";
    const { success } = await env.LIMITER.limit({ key });
    return success ? new Response(`ok for ${key}\n`) : new Response(`rate limited: ${key}\n`, { status: 429 });
  },
};
