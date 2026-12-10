# KV

```toml
[[kv_namespaces]]
binding = "NOTES"
id = "notes"          # the namespace name; omitted = the binding name
```

`get` (text, json, `getWithMetadata`, bulk get up to 100 keys), `put` (`expirationTtl` at least 60 s, `expiration`, `metadata` up to 1 KB, values up to 25 MB), `delete`, and `list` (sorted, `prefix`, `cursor`, `limit` up to 1000) behave as on Cloudflare. Keys are up to 512 bytes. Each tenant and namespace is isolated: a worker only holds a token for its own tenant.

Backing: Valkey. One hash per key (value, metadata, expiry; expires natively) and one sorted set per namespace so `list()` is ordered and paged.

Differences: no `cacheTtl` edge caching (accepted, ignored); values are stored as sent, no eventual-consistency window. Samples: `examples/kv-counter`, `examples/kv-notes`.
