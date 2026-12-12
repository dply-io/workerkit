// The JS half of a Go Worker: wasm_exec.js (Go's own, from $(go env GOROOT)/lib/wasm) comes first in the same
// file (build.sh concatenates them) and go.wasm sits next to it, imported as a precompiled module because
// workerd will not compile wasm from bytes at runtime. Go starts on the first call (timers and I/O are not
// allowed in the global scope) and then stays resident in the isolate.
import mod from "./go.wasm";

let started = false;
function start() {
  if (started) return;
  started = true;
  const go = new Go();
  // run() is async but executes synchronously until Go's main parks in select{}, by which time Run has registered the handlers
  go.run(new WebAssembly.Instance(mod, go.importObject)).catch((e) => { started = false; console.error("go exited:", e); });
}

// Overlapping requests share one Go scheduler and so one Go timer (time.Sleep, context timeouts), armed from
// whichever request ran Go last; workerd cancels a request's timers when the request ends, which would lose
// a sleep another request is waiting on. So every request that ran Go stays alive (ctx.waitUntil) until no
// Go call is in flight: a timer's owner always outlives the timer's users. And a request with nothing pending
// of its own (Go's timer is another request's) would be cancelled as hung, so each waiting request keeps a
// timer of its own.
let active = 0;
globalThis.__workerHold = (d) => { active += d; };
// polled with the request's own timer: resolving a promise from another request's context is refused
const quiet = () => new Promise((r) => { if (active === 0) return r(); const t = setInterval(() => { if (active === 0) { clearInterval(t); r(); } }, 20); });
globalThis.__workerWaitUntil = (ctx, p) => ctx.waitUntil(p);

async function run(name, a, env, ctx) {
  start();
  __workerHold(1);
  const beat = setInterval(() => {}, 1000);
  try {
    return await globalThis.__worker[name](a, env, ctx);
  } finally {
    clearInterval(beat);
    __workerHold(-1);
    ctx.waitUntil(quiet());
  }
}

export default {
  async fetch(request, env, ctx) {
    const r = await run("fetch", {
      method: request.method,
      url: request.url,
      headers: [...request.headers],
      body: new Uint8Array(await request.arrayBuffer()),
    }, env, ctx);
    return new Response(r.status === 204 || r.status === 304 || r.body.length === 0 ? null : r.body, { status: r.status, headers: r.headers });
  },
  queue: (batch, env, ctx) => run("queue", batch, env, ctx),
  scheduled: (event, env, ctx) => run("scheduled", event, env, ctx),
  tail: (events, env, ctx) => run("tail", events, env, ctx),
};
