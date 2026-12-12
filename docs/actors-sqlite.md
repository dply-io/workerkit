# SQLite in an actor

Every actor has its own SQLite database (the Durable Object's SQL storage). Use `c.state` for small values you read whole, and SQL for anything you want to query, order or page through. The sample is the `notes` actor of `examples/actors-guide`.

```js
const notes = actor({
  onMigrate(c) {
    c.sql.exec("CREATE TABLE IF NOT EXISTS notes (id INTEGER PRIMARY KEY, body TEXT NOT NULL, at INTEGER NOT NULL)");
    const cols = c.db.execute("PRAGMA table_info(notes)").map((r) => r.name); // add a column once, on the next wake
    if (!cols.includes("tag")) c.sql.exec("ALTER TABLE notes ADD COLUMN tag TEXT");
  },
  actions: {
    add: (c, body, tag = null) => c.db.execute("INSERT INTO notes (body, at, tag) VALUES (?, ?, ?) RETURNING id, body, tag", body, Date.now(), tag)[0],
    list: (c, limit = 20) => c.db.execute("SELECT id, body, tag FROM notes ORDER BY id DESC LIMIT ?", limit),
    count: (c) => c.sql.exec("SELECT COUNT(*) AS n FROM notes").one().n,
  },
});
```

## `c.db` and `c.sql`

- `c.db.execute(sql, ...binds)` runs one statement and returns the rows as an array of plain objects (empty for statements that return none). Use `?` placeholders and pass values as binds; never build SQL with string concatenation.
- `c.sql` is the Durable Object's raw `SqlStorage`: `c.sql.exec(sql, ...binds)` returns a cursor with `.toArray()`, `.one()` and column metadata. Use it for DDL and when you need `.one()`.

`RETURNING` works, so an insert can hand back the new row (`add` above).

There is no automatic rollback: if an action throws after a write, the write stays. Put related changes in one statement, or check everything before the first write.

## Migrations: `onMigrate`

`onMigrate(c)` runs on every wake, before `onCreate` and `onWake`. Make it idempotent: `CREATE TABLE IF NOT EXISTS`, then check the schema and apply what is missing. The sample adds the `tag` column to a table that existed without it, with a `PRAGMA table_info` check:

```js
    const cols = c.db.execute("PRAGMA table_info(notes)").map((r) => r.name); // add a column once, on the next wake
    if (!cols.includes("tag")) c.sql.exec("ALTER TABLE notes ADD COLUMN tag TEXT");
```

Because it runs on every wake, keep it cheap: no data backfills that scan large tables. For a one-time backfill, record a version in a table and branch on it.

An actor that has never been woken since you deployed new code is migrated on its next wake, one actor at a time: there is no "migrate everything now". Code must therefore tolerate old and new schemas side by side until every actor has woken, or do its own checks.

## Reserved tables

Tables whose names start with `_wk_` belong to the runtime (`_wk_meta`, `_wk_timers`, `_wk_queue`, plus `_wk_wf_*` for workflows and `_wk_stream_*` for streams). Do not create or modify them. The inspector refuses any SQL that mentions `_wk_`, and it hides them from the table list.

## Looking at the data

The [inspector](actors-inspector.md) lists an actor's tables and runs read-only queries:

```
POST /actors/_inspect/notes/%5B%22demo%22%5D/db/query     {"sql":"SELECT id, body, tag FROM notes ORDER BY id"}
200 {"rows":[{"id":1,"body":"buy milk","tag":"home"},{"id":2,"body":"ship it","tag":null}]}
```

## Where the data lives

On `workerkit serve`, in workerd's Durable Object files under the `--state` directory (see [durable-objects.md](durable-objects.md)). Back up that directory.
