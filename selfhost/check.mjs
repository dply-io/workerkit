// Smoke test for a running actors-chat (Node 22+):
//   node selfhost/check.mjs [url]          say one message in room "check", print the history
//   node selfhost/check.mjs [url] --no-say  only print the history (use it after a restart)
import { createClient } from "../js/actors/client.js";

const args = process.argv.slice(2);
const url = args.find((a) => !a.startsWith("--")) ?? "http://actors-chat.localhost:8787";
const room = createClient(url).chat.getOrCreate(["check"]);
if (!args.includes("--no-say")) console.log("said:", await room.say("check", "hello at " + new Date().toISOString()));
const hist = await room.history();
console.log(`history: ${hist.length} message(s)`);
for (const m of hist) console.log(" ", m.id, m.who + ":", m.text);
if (hist.length === 0) process.exit(1);
