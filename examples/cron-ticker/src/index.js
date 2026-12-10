// scheduled() records every run in KV; GET / shows them. The worker sleeps between runs
// and is woken by the host at each matching minute.
export default {
  async scheduled(event, env) {
    await env.TICKS.put(`${event.cron}@${new Date(event.scheduledTime).toISOString()}`, "ran");
  },
  async fetch(req, env) {
    const { keys } = await env.TICKS.list();
    return Response.json(keys.map((k) => k.name));
  },
};
