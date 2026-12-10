import { WorkerEntrypoint } from "cloudflare:workers";

// The default entrypoint: RPC methods and fetch.
export default class extends WorkerEntrypoint {
  async add(a, b) {
    return a + b;
  }
  async describe(when, bytes, nothing) {
    return { weekday: when.getUTCDay(), length: bytes.length, nothing: nothing === undefined, map: new Map([["k", 1]]) };
  }
  async boom() {
    throw new Error("boom from svc-back");
  }
  async fetch(req) {
    return new Response("back says hi to " + new URL(req.url).pathname + "\n");
  }
}

// A named entrypoint; its props come from the caller's wrangler.toml.
export class Greeter extends WorkerEntrypoint {
  async greet(name) {
    return `${this.ctx.props?.greeting ?? "hello"}, ${name}`;
  }
}
