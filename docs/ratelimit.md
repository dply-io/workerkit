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

## Using it from a worker

```js
export default {
  async fetch(req, env) {
    const key = new URL(req.url).searchParams.get("key") ?? req.headers.get("cf-connecting-ip") ?? "anonymous";
    const { success } = await env.LIMITER.limit({ key });
    return success ? new Response(`ok for ${key}\n`) : new Response(`rate limited: ${key}\n`, { status: 429 });
  },
};
```

With `limit = 3` and `period = 60`, the first three calls for a key in a minute answer `200` and the fourth answers `429`. A different key has its own counter.

## What the key is

The key is any string you choose. It decides who shares a counter: a user id limits each user, an IP address limits each address, a constant limits the whole route. Keys are scoped to the tenant and the `namespace_id`, so two limiters with different ids never share a count, even for the same key.

## Several limits

Declare more than one binding, each with its own name and `namespace_id`:

```toml
[[ratelimits]]
name = "LOGIN_LIMITER"
namespace_id = "1001"
simple = { limit = 5, period = 60 }

[[ratelimits]]
name = "API_LIMITER"
namespace_id = "1002"
simple = { limit = 1000, period = 60 }
```

## What to know

- **The window is fixed.** A 60 second period resets at the top of each minute, so a burst at the end of one window and the start of the next can pass up to twice the limit.
- **The count is exact and global.** Every instance of the worker shares one Valkey counter per key per window. Cloudflare counts per location and is eventually consistent.
- **Counters clean themselves up.** Each is one `INCR` with an `EXPIRE`, so old windows disappear on their own.
- **Without `VALKEY_ADDR`** counters are in memory, so they reset on a restart and are not shared between workerkit processes. That is fine locally.
- **Config comes from `wrangler.toml`.** To change a limit, edit the file and deploy again; the worker cannot raise its own limit.

## Try it

`sh scripts/try-ratelimit.sh` runs the `ratelimit-api` example and calls it four times. The hosted copy is on the [demos page](https://base.dply.io/demos); call it with `?key=` and your own key. Related: [kv.md](kv.md), [cache.md](cache.md).
