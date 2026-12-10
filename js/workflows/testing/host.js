// In-memory engine host with a manual clock, for tests.
export function memHost() {
  let stored = null;
  const queues = new Map();
  let t = 1000;
  const host = {
    timers: new Map(),
    wake: null, // set by the test: called by advance() when a timer is due
    now: () => t,
    saves: 0,
    history: () => stored && JSON.parse(stored),
    async load() { return stored && JSON.parse(stored); },
    async save(h) { host.saves++; stored = JSON.stringify(h); },
    setTimer(id, at) { host.timers.set(id, at); },
    clearTimer(id) { host.timers.delete(id); },
    async takeQueue(name, n) { return (queues.get(name) ?? []).splice(0, n); },
    send(name, body, id) { (queues.get(name) ?? queues.set(name, []).get(name)).push({ id, body }); },
    async advance(ms) {
      t += ms;
      const due = [...host.timers].filter(([, at]) => at <= t);
      for (const [id] of due) host.timers.delete(id);
      return due.length && host.wake ? host.wake() : undefined;
    },
  };
  return host;
}
