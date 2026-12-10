import { DurableObject } from "cloudflare:workers";

// A facet is a Durable Object class that runs inside another object, with its own SQLite storage.
// This also uses the modern class style (extends DurableObject) and an alarm.
export class Child extends DurableObject {
  bump() {
    this.ctx.storage.sql.exec("CREATE TABLE IF NOT EXISTS n (v INTEGER)");
    this.ctx.storage.sql.exec("INSERT INTO n VALUES (1)");
    return this.ctx.storage.sql.exec("SELECT COUNT(*) AS c FROM n").one().c;
  }
}

export class Parent extends DurableObject {
  async fetch(req) {
    const url = new URL(req.url);
    if (url.pathname === "/alarm") {
      await this.ctx.storage.setAlarm(Date.now() + 2000);
      return new Response("alarm in 2 s\n");
    }
    const facet = this.ctx.facets.get("kid", () => ({ class: this.ctx.exports.Child }));
    const fired = (await this.ctx.storage.get("fired")) ?? 0;
    return Response.json({ facetCount: await facet.bump(), alarmsFired: fired });
  }
  async alarm() {
    await this.ctx.storage.put("fired", ((await this.ctx.storage.get("fired")) ?? 0) + 1);
  }
}

export default { fetch: (req, env) => env.PARENT.get(env.PARENT.idFromName("p")).fetch(req) };
