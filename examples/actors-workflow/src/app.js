// An order as a durable workflow (@workerkit/workflows) next to an event log stream (@workerkit/streams).
// Bundle with: node workers/js/bundle.mjs actors-workflow   (writes src/index.js, which is what deploys)
//   POST /actors/order/<key>/action/start {"args":[{"item":"book"}]}   starts the run (once per key)
//   POST /actors/order/<key>/queue/approve {"body":{"by":"ann"}}        lets it past the approval wait
//   POST /actors/order/<key>/action/status                              running / sleeping / done …
//   PUT|POST|GET /actors/log/<key>/request/                              a Durable Streams endpoint
import { actor, setup } from "@workerkit/actors";
import { workflow } from "@workerkit/workflows";
import { stream } from "@workerkit/streams";

const order = actor(workflow(async (ctx, input) => {
  const reserved = await ctx.step("reserve", () => ({ item: input.item, at: Date.now() }));
  await ctx.sleep("settle", 300);
  const approval = await ctx.queue.next("approve", { timeout: 600_000 });
  if (!approval) return { cancelled: true };
  return ctx.step("ship", () => ({ shipped: reserved.item, by: approval.body?.by ?? null }));
}));

const log = actor(stream({ contentType: "text/plain", longPollMs: 5000, sseMs: 5000 }));

const app = setup({
  use: { order, log },
  async fetch(request) {
    const url = new URL(request.url);
    // lets a scripted check wait out the workflow's sleep without a client-side timer
    if (url.pathname === "/wait") { await new Promise((r) => setTimeout(r, Math.min(Number(url.searchParams.get("ms")) || 0, 5000))); return new Response("ok\n"); }
    if (url.pathname === "/") return new Response("actors-workflow: see the comments in app.js\n");
    return new Response("not found\n", { status: 404 });
  },
});

export const Actor = app.Actor;
export default app;
