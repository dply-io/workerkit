// The secret lives in an org-level store shared by workers and is read at call time.
export default {
  async fetch(req, env) {
    const key = await env.STRIPE_KEY.get();
    return Response.json({ length: key.length, prefix: key.slice(0, 3) });
  },
};
