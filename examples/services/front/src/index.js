import { WorkerEntrypoint } from "cloudflare:workers";

export class Local extends WorkerEntrypoint {
  hi(who) {
    return `local entrypoint says hi to ${who}`;
  }
}

// GET /fetch -> BACK.fetch, /add -> RPC add, /types -> RPC with Date, bytes, undefined,
// /exports -> ctx.exports.Local, /greet -> the named entrypoint with props, /boom -> an error thrown across the binding
export default {
  async fetch(req, env, ctx) {
    const path = new URL(req.url).pathname;
    if (path === "/fetch") return env.BACK.fetch("http://back/some/path");
    if (path === "/add") return Response.json({ sum: await env.BACK.add(2, 40) });
    if (path === "/types") {
      const r = await env.BACK.describe(new Date(Date.UTC(2026, 11, 8)), new Uint8Array([1, 2, 3]), undefined);
      return Response.json({ ...r, map: [...r.map] });
    }
    if (path === "/exports") return new Response((await ctx.exports.Local.hi("tom")) + "\n");
    if (path === "/greet") return new Response((await env.GREETER.greet("tom")) + "\n");
    if (path === "/boom") {
      try {
        await env.BACK.boom();
      } catch (e) {
        return new Response(`caught: ${e.message}\n`);
      }
    }
    return new Response("not found\n", { status: 404 });
  },
};
