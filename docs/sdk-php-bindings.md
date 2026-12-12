# PHP bindings

workerd has no PHP runtime, so PHP cannot hold a binding. It calls them from outside, over HTTP, through a small **bridge Worker** that exposes its own bindings. The PHP package `workerkit/bindings` (`sdk/php-bindings`, namespace `Workerkit\Bindings`) is the client. It needs `ext-curl` and `ext-json`, nothing else, and works in plain PHP or Laravel.

```
PHP / Laravel  --HTTPS + bearer token-->  bridge Worker  --bindings-->  KV, R2, D1, queues, services, ...
```

Source: bridge `workers/bridge/bridge.js` (one file, no imports; tests `node --test workers/bridge/bridge.test.mjs`), client `sdk/php-bindings`, a deployable example with a demo script per binding `examples/php-bindings`.

## Try it live

https://php-bindings-demo-vo3tc4.on-dply.live runs the scripts in `examples/php-bindings/php` against a hosted bridge (`demo-php-bridge`) and shows each one's output beside its source: KV, D1, queues, cache, Durable Objects, workflows, rate limit and analytics. The app is `examples/php-bindings/hosted-php`, a small PHP container on dply Edge.

## Set up the bridge

Copy `examples/php-bindings/bridge` (its `wrangler.toml` lists every binding; keep the ones you use), or add the bridge to your own Worker: `export { default } from "./bridge.js"`, or call `bridge(request, env)` from your `fetch` for the paths under `/v1`.

```toml
[vars]
BRIDGE_BINDINGS = "NOTES,FILES,DB,JOBS,cache:pages"   # the only bindings PHP can reach
BRIDGE_RPC = "BACK.add"                                # RPC methods PHP may call (none by default)
# BRIDGE_SECRETS = "STRIPE_KEY"                        # Secrets Store values PHP may read
# BRIDGE_D1_EXEC = "1"                                 # D1 exec / DDL (off by default)
```

```
wrangler secret put BRIDGE_TOKEN        # 16+ characters; locally a line in .dev.vars
```

Locally, `sh examples/php-bindings/serve.sh` runs the example with R2 (needs `minio` on PATH) and a stand-in AI server, then run any demo, e.g. `php examples/php-bindings/php/kv.php`.

## Security model

- **Token.** Every call needs `Authorization: Bearer <BRIDGE_TOKEN>`, compared in constant time (SHA-256 digests XORed). If the secret is unset or shorter than 16 characters the bridge answers 503 to everything. The token is checked before routing, so an unauthenticated caller learns nothing about which bindings exist. The token travels in a header, never the URL.
- **Read-only token (optional).** Set a second secret `BRIDGE_READ_TOKEN` (16+ characters) and a caller holding it may only use read routes: KV `get`/`list`, R2 `get`/`head`/`list`, cache `get` and `GET /v1`. Everything else is 403 `read_only`. D1, queues, services, AI and the rest need the full token.
- **Allow-list.** Only names in `BRIDGE_BINDINGS` are reachable (403 `not_exposed` otherwise; empty list: nothing). The binding's real type must match the route (`/v1/d1/NOTES` is a 400). Only binding objects can be listed: a variable or secret string is never returned, even if named, and `env` is never enumerated. The Cache API is exposed per namespace as `cache:NAME`.
- **RPC is denied by default.** A service or Durable Object method can be called only if the exact `Binding.method` pair is in `BRIDGE_RPC`, e.g. `BRIDGE_RPC = "BACK.add,COUNTER.hit"` (otherwise 403 `rpc_denied`). `fetch` forwarding to an exposed service or object needs no entry.
- **Secrets Store needs a second list.** A secret's value is returned only if its binding is in both `BRIDGE_BINDINGS` and `BRIDGE_SECRETS` (403 `secret_not_listed` otherwise).
- **D1 is single-statement by default.** `exec`, DDL (`CREATE`, `DROP`, `ALTER`), `PRAGMA`, `ATTACH` and `;`-chained scripts are 403 `d1_exec_off` unless `BRIDGE_D1_EXEC = "1"`. `query` and `batch` with bound params of one SELECT, INSERT, UPDATE, DELETE or WITH statement always work. The check is a keyword and `;` test, not a SQL parser: a `;` inside a string literal is refused (use a bound param).
- **No SSRF.** Service, Durable Object and browser forwarding go to that binding only, with a fixed internal host; the path must start with a single `/`, and `Authorization`, `Cookie`, `Host` and `Upgrade` are not forwarded. RPC method names are plain identifiers (no `then`, `constructor`, prototype names).
- **Limits, counted on the real bytes.** JSON bodies 1 MiB, KV values 25 MiB, service/cache bodies 10 MiB, R2 uploads 100 MiB (`BRIDGE_MAX_BODY`), batches 100, keys 512 bytes (KV) or 1024 (R2). A body larger than the limit is 413 whatever its `Content-Length` says: the bridge counts the bytes as they arrive and stops reading. R2 uploads still need a `Content-Length` (411 without one), and on workerd a body that differs from it is rejected. Keys, paths and names travel in the query string, so clients cannot collapse `../`.

Treat the token like a database password and give each PHP app its own bridge Worker with the narrowest allow-list. A leaked full token reaches everything on that list (reads, writes, the RPC methods and secrets you listed); a leaked read token only reads KV, R2 and the cache.

## Client

```php
use Workerkit\Bindings\Bindings;

$b = new Bindings('https://bridge.example.workers.dev', token: $token);
// local workerkit: new Bindings('http://127.0.0.1:8787', token: $t, headers: ['X-Worker' => 'php-bridge'])
$b->bindings();    // what this token can reach: [['name' => 'NOTES', 'kind' => 'kv'], ...]
```

Failures throw `BindingsError` with `->errorCode` (`unauthorized`, `read_only`, `rpc_denied`, `secret_not_listed`, `d1_exec_off`, `not_exposed`, `wrong_kind`, `no_binding`, `bad_request`, `too_large`, `binding_error`, `transport`, `bad_response`) and `->status`. A missing key, object or cache entry is `null`, not an error.

| Handle | Methods |
|---|---|
| `kv($n)` | `get`, `getWithMetadata`, `put($k, $v, ttl:, expiration:, metadata:)`, `delete`, `list(prefix:, limit:, cursor:)`. Values are binary-safe strings. |
| `r2($n)` | `put($k, string\|resource, contentType:, metadata:)`, `get($k, $sink = null)`, `head`, `delete`, `list(prefix:, delimiter:, limit:, cursor:)`. A resource uploads and a `$sink` downloads as a stream. |
| `d1($n)` | `query($sql, $params)` rows, `first`, `run` (meta: `changes`, `last_row_id`), `raw`, `batch([...])`, `exec`. Params: strings, numbers, booleans, null (no blobs). |
| `queue($n)` | `send($body, delaySeconds:)`, `sendBatch($bodies)`. Send only. |
| `cache($n)` | `get`, `put($k, $v, ttl:, contentType:)`, `delete`. Allow-list entry `cache:NAME`. |
| `service($n)` | `fetch($path, $method, $body, $headers)` returns a `Response` (`status`, `headers`, `body`, `json()`); `rpc($method, ...$args)`. |
| `durableObject($n)->get($name)` | the same `fetch` and `rpc`, on the object named `$name` (`idFromName`). |
| `ai($n)` | `run($model, $inputs, $options)`. No streaming helper. |
| `analytics($n)` | `write(indexes:, blobs:, doubles:)`. |
| `rateLimit($n)` | `limit($key)` returns `true` while within the limit. |
| `secret($n)` | `get()`. |
| `email($n)` | `send([from, to, subject, text, html, cc, bcc, replyTo, headers])`. No raw MIME. |
| `workflow($n)` | `create($params, id:)` returns the id, `status($id)`, `sendEvent($id, $type, $payload)`, `control($id, 'pause'\|'resume'\|'terminate'\|'restart')`. |
| `browser($n)` | `fetch` (plain HTTP only; no DevTools WebSocket). |
| `vectorize($n)` | `describe`, `query`, `insert`, `upsert`, `getByIds`, `deleteByIds`. |

Service, Durable Object and RPC arguments and results must be JSON: no Dates, Maps or binary (use KV or R2 for bytes).

## Laravel

The package registers a service provider and a `Bindings` facade through package discovery. Put the settings in `config/services.php`:

```php
'workerkit' => ['url' => env('WORKERKIT_BRIDGE_URL'), 'token' => env('WORKERKIT_BRIDGE_TOKEN')],
```

```php
use Workerkit\Bindings\Bindings;

public function store(Bindings $b) { $b->queue('JOBS')->send(['order' => 42]); }
// or the facade: \Bindings::kv('NOTES')->get('k')
```

(The provider is a few lines and is syntax-checked but not run under a Laravel app in this repo's tests.)

## HTTP API

For other languages: `/v1/<kind>/<BINDING>/<op>`, JSON answers `{"ok":true,"value":...}` or `{"ok":false,"error":{"code","message"}}`, raw bytes for `kv/get`, `r2/get`, `cache/get` and forwarded fetches. Keys and names are query parameters (`?key=`, `?name=`, `?path=`). `GET /v1` lists the exposed bindings. Read `workers/bridge/bridge.js`: the route table is the `kinds` object.

## What works, and what does not

| Binding | PHP | Notes |
|---|---|---|
| KV, R2, Cache, Queues (send), Dispatch namespaces, Actors (the `workerkit/actors` client), Service fetch and RPC, Durable Objects (fetch, RPC), AI, Analytics Engine, Rate limit, Secrets Store, Workflows | works | verified by `tests/LiveTest.php` against workerd (R2 on minio). |
| D1 | works with a database behind the engine | needs libSQL sqld locally; the bridge's D1 mapping is tested in Node against SQLite; `d1.php` also runs against hosted D1 (the live demo). |
| Send Email | works with SMTP | needs `SMTP_URL` on the engine; without it the call reports a clear `binding_error`. |
| Browser | partial | plain HTTP only; the DevTools WebSocket needs a Worker in between. Needs Chromium behind the engine. |
| Vectorize | untested | generic pass-through; no local backend to run it against. |
| Queue consumers, Cron, Tail | works, through a Receiver | the other direction, see below. Verified by `LiveTest.php` (a `php -S` receiver). |
| Workflow classes, Durable Object classes, actor classes | not PHP | these are Worker code. PHP starts them and reads their results. |
| Multi-worker | partial | PHP calls several workers (`BACK`, a customer worker, an actors worker) through service and dispatch bindings; PHP itself is not a Worker. |
| Worker Loader | works | `$b->loader('LOADER')->get(...)->fetch()`. The loaded code is untrusted: no env, no network, size caps; see below. Verified by `tests/LiveTest.php` against workerd. |
| Assets, Hyperdrive, Facets, env vars | not exposed | see each binding's page for the PHP route (PDO for Hyperdrive; an assets binding is a fetcher, so `service()->fetch()` should reach it, not run). |

## Queues, cron and tail: PHP as the handler

A Worker handler runs inside workerd, so PHP cannot be one. The bridge turns it around: its `queue()`, `scheduled()` and `tail()` handlers `POST` the event to a URL of yours (the `PHP_URL` var, via `toPhp` in `bridge.js`) with the bridge token as the bearer, and `Workerkit\Bindings\Receiver` on your side checks the token and calls your function:

```php
(new Receiver($token, [
    'queue'     => fn (array $batch) => ...,  // ['queue', 'messages' => [['id','body','timestamp','attempts']]]; return ['retry' => [ids]] to retry some
    'scheduled' => fn (array $tick) => ...,   // ['cron', 'scheduledTime']
    'tail'      => fn (array $t) => ...,      // ['events' => [['scriptName','outcome','url','status','logs','exceptions']]]
]))->serve();
```

A 2xx answer acks the batch; an error retries it. Cron runs from the `[triggers] crons` in the bridge's wrangler.toml, and tail events come from the workers that list the bridge in `tail_consumers`. `examples/php-bindings/php/receiver.php` is a working receiver. `PHP_URL` must be reachable from the Worker: locally on loopback, start `serve.sh` with `PHP_URL=http://127.0.0.1:PORT/` (it sets `WORKERKIT_LOCAL_OUTBOUND=1`, which lets the engine's `fetch()` reach private addresses; never set that in production).

Dispatch: `$b->dispatch('DISPATCH')->get('acme')->fetch('/path')` calls the customer worker `customers--acme`. The namespace must be named in `BRIDGE_DISPATCH`; that runs other people's code, so keep it off a public bridge (the hosted demo does).

Worker Loader: `$b->loader('LOADER')->get('hello-v1', 'main.js', ['main.js' => $source])->fetch('/path')` runs `$source` (an ES module, names end in `.js` or `.mjs`) in its own isolate and returns its answer. The binding must be in `BRIDGE_BINDINGS` and `BRIDGE_LOADERS`, and the full token is needed (the read token is refused). Because the code is untrusted, the bridge fixes what it gets: no `env` (PHP cannot pass any, and a request that names `env` or `globalOutbound` is refused with `loader_denied`), no network (`globalOutbound: null`), at most 16 modules and 1 MiB of source, at most 1 MiB of answer, and module names of letters, digits, `_ . -` and `/` only (no `..`, no leading `/`). The bridge adds a digest of the code to the isolate id, so new code under an old id is a new isolate. Not set up for you: CPU and memory limits beyond the engine's own; a loop in the code runs until the engine stops it. The demo is `examples/php-bindings/php/loader.php`.

Not covered: WebSockets, streaming AI output in the client, R2 multipart and range reads, request signing. There is one full token and one read token, not per-binding scopes.
