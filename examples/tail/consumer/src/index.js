// tail() receives one event per invocation of the producer: outcome, request, logs, exceptions.
export default {
  async tail(events, env) {
    for (const e of events) {
      await env.EVENTS.put(`${e.eventTimestamp}-${Math.random().toString(36).slice(2, 6)}`, JSON.stringify({
        script: e.scriptName, outcome: e.outcome, url: e.event?.request?.url, status: e.event?.response?.status,
        logs: e.logs.map((l) => `${l.level}: ${l.message.join(" ")}`), exceptions: e.exceptions.map((x) => x.message),
      }));
    }
  },
  async fetch(req, env) {
    const out = [];
    for (const k of (await env.EVENTS.list()).keys) out.push(JSON.parse(await env.EVENTS.get(k.name)));
    return Response.json(out);
  },
};
