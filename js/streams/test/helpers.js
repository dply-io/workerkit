import { DatabaseSync } from "node:sqlite";
// SqlStorage-shaped handle over node:sqlite.
export function fakeSql() {
  const db = new DatabaseSync(":memory:");
  return { exec: (sql, ...b) => { const rows = db.prepare(sql).all(...b); return { toArray: () => rows }; } };
}
export function fakeC() {
  const events = [];
  return { sql: fakeSql(), vars: {}, broadcast: (e, ...a) => events.push([e, ...a]), events };
}
export const req = (method, body, headers = {}, qs = "") =>
  new Request(`http://x/actors/s/%5B%22a%22%5D/request/${qs}`, { method, body, headers });
