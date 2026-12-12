import { DurableObject } from "cloudflare:workers";

// The facet host and the facet are JavaScript classes (Go cannot define a Durable Object class).
// Go addresses the Parent and calls it; the Parent runs the Child as a facet with its own SQLite.
export class Child extends DurableObject {
  bump() {
    this.ctx.storage.sql.exec("CREATE TABLE IF NOT EXISTS n (v INTEGER)");
    this.ctx.storage.sql.exec("INSERT INTO n VALUES (1)");
    return this.ctx.storage.sql.exec("SELECT COUNT(*) AS c FROM n").one().c;
  }
}

export class Parent extends DurableObject {
  async fetch() {
    const facet = this.ctx.facets.get("kid", () => ({ class: this.ctx.exports.Child }));
    return Response.json({ facetCount: await facet.bump() });
  }
}
