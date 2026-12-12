// @workerkit/actors/client: talks to a worker that called setup() from @workerkit/actors.
// Works in Node 22+ and browsers (global fetch and WebSocket), no dependencies.

export class ActorError extends Error {
  constructor(code, message, metadata) { super(message); this.name = "ActorError"; this.code = code; this.metadata = metadata; }
}

const keyOf = (k) => (k === undefined ? [] : Array.isArray(k) ? k.map(String) : [String(k)]);
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

// `token` is a project token for the hosted gateway (url = https://<gateway>/v1/<worker>): sent as a
// Bearer header on REST calls and as ?token= on the WebSocket, which cannot set headers.
export function createClient(url, { fetch: fetchFn, WebSocket: WS, token } = {}) {
  const base = String(url).replace(/\/+$/, "");
  const doFetch = (...a) => (fetchFn ?? globalThis.fetch)(...a);

  async function post(path, body) {
    const res = await doFetch(`${base}${path}`, { method: "POST", headers: { "content-type": "application/json", ...(token ? { authorization: `Bearer ${token}` } : {}) }, body: JSON.stringify(body) });
    let j;
    try { j = await res.json(); } catch { throw new ActorError("bad_response", `HTTP ${res.status}`); }
    if (!j.ok) throw new ActorError(j.error?.code ?? "error", j.error?.message ?? `HTTP ${res.status}`, j.error?.metadata);
    return j.value;
  }

  function handle(name, key, { input, create = true } = {}) {
    const root = `/actors/${encodeURIComponent(name)}/${encodeURIComponent(JSON.stringify(key))}`;
    const action = (a, ...args) => post(`${root}/action/${encodeURIComponent(a)}`, { args, input, create });
    const own = {
      name, key, action,
      send: (queue, body, { wait } = {}) => post(`${root}/queue/${encodeURIComponent(queue)}`, { body, wait, create }),
      connect: (params) => connect(`${root}/connect`, params),
    };
    return new Proxy(own, {
      get: (t, p) => (p in t ? t[p] : typeof p === "symbol" || p === "then" ? undefined : (...args) => action(p, ...args)),
    });
  }

  function connect(path, params) {
    const Sock = WS ?? globalThis.WebSocket;
    const qs = [params === undefined ? "" : `params=${encodeURIComponent(JSON.stringify(params))}`, token ? `token=${encodeURIComponent(token)}` : ""].filter(Boolean).join("&");
    const wsUrl = base.replace(/^http/, "ws") + path + (qs && "?" + qs);
    const listeners = new Map(); // event -> Set<cb>
    const pending = new Map(); // id -> {resolve, reject}
    const hooks = { open: new Set(), close: new Set() };
    let ws, closed = false, attempt = 0, nextId = 1, ready, openNow;
    const arm = () => (ready = new Promise((r) => (openNow = r)));
    arm();
    const raw = (o) => ws.send(JSON.stringify(o));

    function open() {
      ws = new Sock(wsUrl);
      ws.onopen = () => {
        attempt = 0;
        for (const ev of listeners.keys()) raw({ t: "sub", event: ev });
        openNow();
        hooks.open.forEach((f) => f());
      };
      ws.onmessage = (e) => {
        let m;
        try { m = JSON.parse(e.data); } catch { return; }
        if (m.t === "event") listeners.get(m.event)?.forEach((cb) => cb(...(m.args ?? [])));
        else if (m.t === "result") {
          const p = pending.get(m.id);
          if (!p) return;
          pending.delete(m.id);
          if (m.ok) p.resolve(m.value);
          else p.reject(new ActorError(m.error?.code ?? "error", m.error?.message ?? "error", m.error?.metadata));
        }
      };
      ws.onclose = async () => {
        for (const p of pending.values()) p.reject(new ActorError("connection_lost", "connection closed"));
        pending.clear();
        if (closed) return;
        arm();
        hooks.close.forEach((f) => f());
        await sleep(Math.min(250 * 2 ** attempt++, 10000));
        if (!closed) open();
      };
    }
    open();

    const own = {
      on(event, cb) {
        let set = listeners.get(event);
        if (!set) {
          listeners.set(event, (set = new Set()));
          if (ws.readyState === 1) raw({ t: "sub", event });
        }
        set.add(cb);
        return () => {
          set.delete(cb);
          if (!set.size) { listeners.delete(event); if (ws.readyState === 1) raw({ t: "unsub", event }); }
        };
      },
      onOpen: (cb) => (hooks.open.add(cb), () => hooks.open.delete(cb)),
      onClose: (cb) => (hooks.close.add(cb), () => hooks.close.delete(cb)),
      async action(name, ...args) {
        if (closed) throw new ActorError("connection_closed", "connection closed");
        await ready;
        const id = nextId++;
        return new Promise((resolve, reject) => { pending.set(id, { resolve, reject }); raw({ t: "action", id, name, args }); });
      },
      close() { closed = true; for (const p of pending.values()) p.reject(new ActorError("connection_closed", "connection closed")); pending.clear(); try { ws.close(1000); } catch {} },
    };
    return new Proxy(own, {
      get: (t, p) => (p in t ? t[p] : typeof p === "symbol" || p === "then" ? undefined : (...args) => t.action(p, ...args)),
    });
  }

  const namespace = (name) => ({
    getOrCreate: (key, opts) => handle(name, keyOf(key), opts),
    get: (key) => handle(name, keyOf(key), { create: false }),
    create: (key, opts) => handle(name, keyOf(key), opts), // an existing actor is simply returned: its onCreate already ran
  });
  return new Proxy({}, { get: (_, p) => (typeof p === "symbol" || p === "then" ? undefined : namespace(p)) });
}
