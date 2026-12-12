# workerkit migrate (design note, not built)

Goal: copy Durable Object data from Cloudflare into a local or self-hosted workerkit state directory.

What exists to build on: workerkit keeps each object's SQLite file under `<state>/root/.data/<worker>/do/`, and a Durable Object class that uses `ctx.storage.sql` or key-value storage reads it the same way here as on Cloudflare.

Plan, smallest first:

1. **Export from Cloudflare with the worker itself.** `workerkit migrate export` deploys (to Cloudflare, with the user's own API token) a small admin Worker bound to the same Durable Object namespace by `script_name` and `class_name`. For each object id it lists (ids come from the Cloudflare API, `GET /accounts/{id}/workers/durable_objects/namespaces/{ns}/objects`), the Worker calls `stub.fetch` on an export hook and streams back `storage.sql` as `.dump`-style statements plus the key-value entries. This needs the class to expose the hook, so the command patches nothing: the user adds a six-line export method to the class (we print it).
2. **Import locally.** `workerkit migrate import --worker NAME FILE` replays each dump into the object's SQLite file with the same id mapping workerkit uses (`idFromName`: the name hashes to the id; ids made by `newUniqueId` keep their hex id).
3. **Verify.** Row counts per table before and after.

Open questions: alarms (copy `getAlarm()` per object into the host's `alarms.json`), WebSocket attachments (not migrated; clients reconnect), objects over a few GB (stream in chunks), and the API's rate limits when a namespace has millions of objects.

We did not build it because step 1 depends on Cloudflare account access that this repository's tests cannot exercise.
