import { WorkerEntrypoint } from "cloudflare:workers";

// The default entrypoint: RPC for mw-api, and the queue consumer.
export default class extends WorkerEntrypoint {
  async results() {
    const out = {};
    for (const k of (await this.env.DONE.list()).keys) out[k.name] = await this.env.DONE.get(k.name);
    return out;
  }
  async queue(batch) {
    for (const m of batch.messages) {
      await this.env.DONE.put(`task:${m.body.n}`, String(m.body.n * 2));
      m.ack();
    }
  }
  async fetch() {
    return new Response("mw-store: RPC and queue consumer\n");
  }
}
