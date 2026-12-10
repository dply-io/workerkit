export default {
  async fetch(req, env) {
    const n = Number((await env.KV.get("n")) || 0) + 1;
    await env.KV.put("n", String(n));
    return new Response(`${env.GREETING} ${n}\n`);
  },
};
