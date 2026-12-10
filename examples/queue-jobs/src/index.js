// POST /send {"n":1} or {"n":1,"fail":true} -> JOBS.send; POST /batch -> sendBatch of three;
// GET /log -> what the consumers did (kept in KV). A message with fail=true is retried once
// and then lands in the "dead" queue, which the same worker also consumes.
export default {
  async fetch(req, env) {
    if (new URL(req.url).pathname === "/") return new Response("queue-jobs: an example dply base worker.\n\nPOST /send {\"n\":1} or {\"n\":1,\"fail\":true} -> JOBS.send; POST /batch -> sendBatch of three;\nGET /log -> what the consumers did (kept in KV). A message with fail=true is retried once\nand then lands in the \"dead\" queue, which the same worker also consumes.\n");
    const url = new URL(req.url);
    if (url.pathname === "/send" && req.method === "POST") {
      await env.JOBS.send(await req.json());
      return new Response("queued\n");
    }
    if (url.pathname === "/batch" && req.method === "POST") {
      await env.JOBS.sendBatch([{ body: { n: 10 } }, { body: { n: 11 } }, { body: { n: 12 }, delaySeconds: 2 }]);
      return new Response("queued 3\n");
    }
    if (url.pathname === "/log") {
      const list = await env.LOG.list();
      const out = {};
      for (const k of list.keys) out[k.name] = await env.LOG.get(k.name);
      return Response.json(out);
    }
    return new Response("not found\n", { status: 404 });
  },

  async queue(batch, env) {
    for (const msg of batch.messages) {
      if (batch.queue === "dead") {
        await env.LOG.put(`dead:${msg.body.n}`, JSON.stringify({ attempts: msg.attempts }));
        msg.ack();
      } else if (msg.body.fail) {
        await env.LOG.put(`failed-attempt:${msg.body.n}:${msg.attempts}`, "retrying");
        msg.retry();
      } else {
        await env.LOG.put(`done:${msg.body.n}`, JSON.stringify({ attempts: msg.attempts, batchSize: batch.messages.length }));
        msg.ack();
      }
    }
  },
};
