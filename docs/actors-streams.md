# Streams

`@workerkit/streams` makes an actor into an append-only log that speaks the [Durable Streams](https://github.com/durable-streams/durable-streams) HTTP protocol: create a stream, append records, read from an offset, and follow it live with long-poll or server-sent events. Records get ordered offsets; a reader that disconnects resumes from the last offset it saw. Use it for event logs, chat history, job progress, and anything where "what happened since I last looked" matters. A stream is an actor, so it has a key like any other.

```js
import { actor, setup } from "@workerkit/actors";
import { stream } from "@workerkit/streams";
```

```js
const events = actor(stream({ contentType: "application/json", longPollMs: 5000, sseMs: 3000 }));

const app = setup({
  use: { counter, room, reminders, notes, jobs, order, poller, napper, doomed, events },
  fetch(request) {
    if (new URL(request.url).pathname === "/") return new Response("actors-guide\n");
    return new Response("not found\n", { status: 404 });
  },
});
```

`stream(options)` returns the actor definition. Options:

| Option | Default | Meaning |
|---|---|---|
| `contentType` | `application/octet-stream` | content type of new streams (a `PUT` can set its own) |
| `ttl` | none | seconds a stream lives after its last read or write |
| `longPollMs` | 30000 | how long a long-poll request waits for data |
| `sseMs` | 60000 | how long an SSE response stays open before ending |
| `pageSize` | 100 | records per read |

The stream's endpoint is the actor's `request/` route: `/actors/{name}/{key}/request/`. The examples below use the `events` actor of `examples/actors-guide`, key `["e-1"]`, JSON content.

## Writing

**Create.** `PUT` makes the stream. Calling it again with the same configuration is fine (`200`); with a different content type or TTL it is `409`.

```
PUT /actors/events/%5B%22e-1%22%5D/request/        Content-Type: application/json
201     Stream-Next-Offset: 0000000000000000
```

**Append.** `POST` adds records. For a JSON stream the body is one JSON value, or an array that is flattened one level into one record per element. For other content types the body is one record of bytes.

```
POST .../request/    {"n":1}              ->  204  Stream-Next-Offset: 0000000000000001
POST .../request/    [{"n":2},{"n":3}]    ->  204  Stream-Next-Offset: 0000000000000003
```

A record is at most 1 MiB (413 above that). An empty body is refused unless it closes the stream. A `Content-Type` that differs from the stream's is `409`.

**Ordering and exactly-once.** Three optional headers make appends safe to retry:

- `Stream-Seq: <string>`: must be greater than the last `Stream-Seq` the stream accepted (compared as text), else `409`. A cheap way to refuse out-of-order writers.
- `Producer-Id`, `Producer-Epoch`, `Producer-Seq` (all three or none): an idempotent producer. A new epoch starts at seq `0`; within an epoch seq must grow by one. A repeat of an accepted seq is a duplicate: answered, not stored again. A gap is `409` with `Producer-Expected-Seq`; an older epoch is `403` `stale_epoch`. With these headers a successful append answers `200` (and `204` for a duplicate), with `Producer-Epoch` and `Producer-Seq` echoed.
- `Stream-Closed: true`: marks the stream finished (with or without a last record). After it, every append is `409`.

**Delete.** `DELETE` removes the stream (`204`). `HEAD` returns the content type, `Stream-Next-Offset`, `Stream-TTL` and `Stream-Closed` without a body. `Stream-Expires-At` is not supported (`400`).

## Reading

`GET .../request/?offset=<offset>` returns the records after that offset.

| `offset` | Starts |
|---|---|
| `-1`, or omitted | from the first record |
| `now` | at the current end: nothing, but the response carries the offset to follow from |
| an offset the stream gave you | after that record |

Offsets are opaque to clients: 16 digits, in order. Anything else is `400 malformed offset`. A response carries `Stream-Next-Offset` (where to continue), `Stream-Up-To-Date: true` when it reached the end, and `Stream-Closed: true` at the end of a closed stream. A JSON stream returns one JSON array.

```
GET .../request/?offset=-1
200  [{"n":1},{"n":2},{"n":3}]    Stream-Next-Offset: 0000000000000003   Stream-Up-To-Date: true
```

A page holds at most `pageSize` records; keep reading from `Stream-Next-Offset` until `Stream-Up-To-Date`.

Reads send `Cache-Control: no-store`, `X-Content-Type-Options: nosniff` and a sandboxing `Content-Security-Policy`, because the writer chooses the content type and a stream must never run as a page on your worker's origin.

### Live: long-poll

`?offset=<tail>&live=long-poll` waits for the next record. `offset` is required. It returns `200` as soon as an append arrives (in the check, 337 ms after a 300 ms delayed append), or `204` with `Stream-Up-To-Date: true` when `longPollMs` passes with nothing new. Both carry `Stream-Next-Offset` and a `Stream-Cursor` to send back as `&cursor=` on the next poll (it lets a CDN collapse many identical polls into one).

```
GET .../request/?offset=0000000000000003&live=long-poll        (an append happens meanwhile)
200  [{"n":4}]
GET .../request/?offset=0000000000000004&live=long-poll        (nothing happens for longPollMs)
204  Stream-Up-To-Date: true
```

### Live: server-sent events

`?offset=-1&live=sse` answers `text/event-stream` and keeps the connection open until `sseMs` ends it or the stream closes. Two event types:

- `event: data`: the next page. A JSON stream sends it as one JSON array on one `data:` line; text streams send the text (a multi-line text becomes several `data:` lines); other content types are base64 and the response has the header `stream-sse-data-encoding: base64`.
- `event: control`: a JSON object with `streamNextOffset`, `streamCursor` (not on a closed stream), `upToDate` and `streamClosed`.

```
event: data
data: [{"n":1},{"n":2},{"n":3},{"n":4}]

event: control
data: {"streamNextOffset":"0000000000000004","streamCursor":"3430071","upToDate":true}
```

Reconnect with `offset` set to the last `streamNextOffset`.

## From inside the actor

The same actor also has actions, for code that already has a client or a connection:

| Action | Does |
|---|---|
| `create({contentType, ttl})` | creates the stream; returns `true` if it was new |
| `append(data, {seq, close, producer})` | appends; `data` is a JSON value (arrays flatten) or a string |
| `read(from, limit)` | `{records: [{offset, data, at}], nextOffset, upToDate, closed}` with `data` decoded (JSON parsed, binary as base64) |
| `info()` | `{contentType, ttl, closed, nextOffset, createdAt}` |

Every appended record is also broadcast to connected clients as a `record` event `{offset, data}`, so a browser can use `conn.on("record", ...)` for live updates and the HTTP read for catching up. Create the stream before the first `append` (call `create`, or pass `{input: {contentType}}` on the first action call; `.connect()` does not carry an input).

## The small client

`@workerkit/streams/client` reads and writes the HTTP protocol without hand-written fetches:

```js
import { openStream } from "@workerkit/streams/client";
const log = openStream("http://my-worker.localhost:8787/actors/events/%5B%22e-1%22%5D/request/", { headers: { authorization: "Bearer ..." } });
await log.create({ contentType: "application/json" });
await log.append({ n: 1 }, { producer: { id: "writer-1", epoch: 0, seq: 0 } });
const { data, nextOffset } = await log.read("-1");
const stop = log.tail("now", (item, offset) => console.log(item));
```

`create`, `append(body, {contentType, seq, producer, close})`, `read(from, {live, cursor, signal})`, `tail(from, onRecord)` (long-polls and calls back per record; returns a function that stops it; retries with backoff) and `delete()`. In the check an append with a producer reported `duplicate: false`, the same append again reported `duplicate: true`, and `seq` 5 after 1 failed with `409 producer sequence gap`; an append after `close` failed with `409 stream is closed`.

Errors from the stream library are plain text with the HTTP status (for example `404 stream not found`), not the JSON error body of actions.
