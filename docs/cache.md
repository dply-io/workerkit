# Cache API

`caches.default` and `caches.open(name)` work as on Cloudflare, without any configuration: `match(request)`, `put(request, response)`, `delete(request)`.

```js
const cache = caches.default;
const hit = await cache.match(request);
if (hit) return hit;
const res = new Response(body, { headers: { "cache-control": "public, max-age=60" } });
ctx.waitUntil(cache.put(request, res.clone()));
return res;
```

What is stored: a response is cached only if it has an explicit lifetime (`s-maxage`, `max-age`, `Expires`, or a `Last-Modified` to take 10% of) and is not `no-store`, `no-cache` or `private`, has no `Set-Cookie`, and has a cacheable status (200, 203, 204, 206, 300, 301, 308, 404, 405, 410, 414, 501). Anything else makes `put` throw, as on Cloudflare. A hit carries `CF-Cache-Status: HIT` and `Age`. `Range` requests get `206`, `If-None-Match` and `If-Modified-Since` get `304`. The key is the full URL including the query string; `Vary` is not applied.

Backing and limits. Entries are per tenant and per cache name, so another tenant's `match` for the same URL misses. A tenant is always bounded by its own quota.

- **Memory** (no `VALKEY_ADDR`): each tenant has its own LRU of 1,000 entries and 16 MiB (a body of at most 1 MiB), and the store has a 256 MiB global cap. When the global cap is reached the rule is fair share: a tenant's share is the cap divided by the tenants holding entries (at most 16 MiB), and only tenants above their share give way, heaviest first. A tenant at or under its share is never touched by another tenant's write; a writer above its share evicts its own oldest entries; if nothing can give way the `put` throws. Expired entries are swept every minute, not on each write.
- **Valkey**: entries are JSON strings with a native expiry, bodies up to 100 MiB. Each tenant is bounded by 1,000 entries and 64 MiB through its own accounting (a sorted set of its keys by expiry and a hash of sizes): a `put` first drops that tenant's expired entries, then evicts that tenant's own soonest-to-expire entries until its caps hold, so one tenant can never evict another's. The server's total is therefore at most tenants times 64 MiB. **Requirement for operators:** set Valkey's `maxmemory` for that total (or fewer tenants) with `maxmemory-policy volatile-ttl` or `noeviction`; with `allkeys-lru` the server itself could evict one tenant's entries to make room for another's. The accounting assumes one engine process (it serializes in-process).

Differences: the cache is one shared store, not per data center (a `put` is visible everywhere at once); no `cf.cacheTtl`/`cacheEverything` on `fetch()` (that is the CDN cache, not this API); Valkey memory is the limit, so give the Valkey a `maxmemory` and an eviction policy in production.

Sample: `examples/cache-api`, `sh scripts/try-cache.sh` (origin runs once, then hits; `delete`; a named cache). Tests: `go test ./cache` (memory; `VALKEY_ADDR` adds Valkey).
