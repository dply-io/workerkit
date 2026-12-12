# KV

```toml
[[kv_namespaces]]
binding = "NOTES"
id = "notes"          # the namespace name; omitted = the binding name
```

`get` (text, json, `getWithMetadata`, bulk get up to 100 keys), `put` (`expirationTtl` at least 60 s, `expiration`, `metadata` up to 1 KB, values up to 25 MB), `delete`, and `list` (sorted, `prefix`, `cursor`, `limit` up to 1000) behave as on Cloudflare. Keys are up to 512 bytes. Each tenant and namespace is isolated: a worker only holds a token for its own tenant.

Backing: Valkey. One hash per key (value, metadata, expiry; expires natively) and one sorted set per namespace so `list()` is ordered and paged.

Differences: no `cacheTtl` edge caching (accepted, ignored); values are stored as sent, no eventual-consistency window. Samples: `examples/kv-counter`, `examples/kv-notes`.

## Using it from a worker

```js
export default {
  async fetch(req, env) {
    const url = new URL(req.url);
    const key = url.pathname.slice(1);
    if (req.method === "PUT") {
      await env.NOTES.put(key, await req.text(), { expirationTtl: 3600, metadata: { by: "docs" } });
      return new Response("saved\n");
    }
    const { value, metadata } = await env.NOTES.getWithMetadata(key);
    if (value === null) return new Response("not found\n", { status: 404 });
    return Response.json({ value, metadata });
  },
};
```

Listing is sorted by key and paged:

```js
let cursor;
do {
  const page = await env.NOTES.list({ prefix: "user:", limit: 100, cursor });
  for (const k of page.keys) console.log(k.name);
  cursor = page.list_complete ? undefined : page.cursor;
} while (cursor);
```

## Limits

| What | Limit |
|---|---|
| Key | 512 bytes |
| Value | 25 MB |
| Metadata | 1 KB |
| `expirationTtl` | at least 60 seconds |
| `list` page | up to 1000 keys |
| Bulk `get` | up to 100 keys |

## How it differs from Cloudflare KV

- Reads see the latest write at once. There is no eventual-consistency window, so a `put` followed by a `get` returns the new value.
- `cacheTtl` is accepted and ignored: nothing is cached at the edge.
- Each tenant and namespace is isolated. A worker holds a token only for its own tenant, so it cannot name another tenant's keys.

## Storage and persistence

Values live in Valkey. A key is one hash holding the value, its metadata and its expiry (it expires natively), and each namespace has one sorted set so `list()` stays ordered and paged. Without `VALKEY_ADDR` the engine keeps keys in memory, which is fine for `workerkit dev` and loses everything on a restart. For anything you want to keep, point `VALKEY_ADDR` at a Valkey or Redis with persistence on. See [self-host.md](self-host.md).

## Try it

`examples/kv-notes` is a small notes API on KV (`PUT`, `GET` and a prefix listing), and `kv-counter` counts requests. Both run on the hosted demos: see [base.dply.io/demos](https://base.dply.io/demos). Related: [cache.md](cache.md) for entries that should expire on their own, [ratelimit.md](ratelimit.md), and [d1.md](d1.md) for rows you query with SQL.
