# Rate limiting

```toml
[[ratelimits]]
name = "LIMITER"
namespace_id = "1001"                  # counters are separate per namespace
simple = { limit = 100, period = 60 }  # requests per key per window; period 1 to 3600 seconds
```

`const { success } = await env.LIMITER.limit({ key })` counts one hit for `key` and says whether it was within the limit. The older `[[unsafe.bindings]]` form with `type = "ratelimit"` is read too.

Fixed windows aligned to the period (a 60 s limit resets at the top of each minute), counted per tenant, namespace and key. The limit and period come from the binding's config, not from the worker's code. A worker cannot read or reset another tenant's counters.

Backing: Valkey (`INCR` + `EXPIRE`, one counter per key per window), memory without `VALKEY_ADDR`. Differences: Cloudflare counts per location and is eventually consistent; here the count is exact and global. Cloudflare allows periods of 10 or 60 only; any 1 to 3600 works here.

Sample: `examples/ratelimit-api`, `sh scripts/try-ratelimit.sh`. Tests: `go test ./ratelimit` (memory; `VALKEY_ADDR` adds Valkey).
