// Worker shim for a Go WASI reactor (go/main.go), loaded as a precompiled wasm module (workerd refuses
// to compile wasm from bytes at runtime). POST {"text": "..."} -> the Go program's JSON reply.
import mod from "./go.wasm";

let inst, mem;
const view = () => new DataView(mem.buffer);
const wasi = {
  sched_yield: () => 0,
  proc_exit: (c) => { throw new Error("go exited " + c); },
  args_get: () => 0, args_sizes_get: (n, sz) => (view().setUint32(n, 0, true), view().setUint32(sz, 0, true), 0),
  environ_get: () => 0, environ_sizes_get: (n, sz) => (view().setUint32(n, 0, true), view().setUint32(sz, 0, true), 0),
  clock_time_get: (_id, _prec, out) => (view().setBigUint64(out, BigInt(Date.now()) * 1000000n, true), 0),
  random_get: (p, n) => (crypto.getRandomValues(new Uint8Array(mem.buffer, p, n)), 0),
  poll_oneoff: () => 0, fd_close: () => 0, fd_fdstat_get: () => 8, fd_fdstat_set_flags: () => 8, fd_prestat_get: () => 8, fd_prestat_dir_name: () => 8,
  fd_write: (fd, iovs, n, out) => { // stdout/stderr -> console
    let w = 0, s = "";
    for (let i = 0; i < n; i++) {
      const p = view().getUint32(iovs + i * 8, true), l = view().getUint32(iovs + i * 8 + 4, true);
      s += new TextDecoder().decode(new Uint8Array(mem.buffer, p, l)); w += l;
    }
    (fd === 2 ? console.error : console.log)(s.trimEnd());
    view().setUint32(out, w, true);
    return 0;
  },
};

function go() {
  if (!inst) {
    inst = new WebAssembly.Instance(mod, { wasi_snapshot_preview1: wasi });
    mem = inst.exports.memory;
    inst.exports._initialize();
  }
  return inst.exports;
}

function handle(text) {
  const x = go(), body = new TextEncoder().encode(text);
  const p = x.alloc(body.length);
  new Uint8Array(mem.buffer, p, body.length).set(body);
  const r = x.handle(p, body.length); // BigInt: ptr<<32 | len
  const op = Number(r >> 32n), len = Number(r & 0xffffffffn);
  const out = new TextDecoder().decode(new Uint8Array(mem.buffer, op, len));
  x.free(p); x.free(op);
  return out;
}

export default {
  async fetch(request) {
    if (request.method !== "POST") return new Response('POST {"text":"..."} to run the Go program\n');
    return new Response(handle(await request.text()), { headers: { "content-type": "application/json" } });
  },
};
