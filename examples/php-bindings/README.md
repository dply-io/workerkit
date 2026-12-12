# php-bindings

The bridge Worker (`bridge/`, built from `workers/bridge/bridge.js`) plus a service it calls (`back/`) and one PHP demo per binding (`php/`). PHP cannot run in workerd, so it calls the bindings over HTTP with a bearer token.

```
WORKERD_BIN=/path/to/workerd sh workers/examples/php-bindings/serve.sh     # http://127.0.0.1:8787
php workers/examples/php-bindings/php/kv.php                                 # r2, d1, queues, cache, service, durable-object, ai, analytics, ratelimit, secrets-store, email, workflows, browser
```

`serve.sh` uses `minio` for R2 and a stand-in OpenAI server for AI when available. D1 needs sqld, email needs SMTP and browser needs Chromium on the engine; those demos report the engine's error without them.

The example's `wrangler.toml` lists the RPC methods the demos call (`BRIDGE_RPC`), the secret the demo reads (`BRIDGE_SECRETS`) and turns D1 exec on for the d1 demo (`BRIDGE_D1_EXEC`, leave it off in production).

Deploy: set `BRIDGE_TOKEN` (a secret, 16+ characters) and edit `BRIDGE_BINDINGS` in `bridge/wrangler.toml`: only the names listed there are reachable. After editing `workers/bridge/bridge.js` run `node workers/js/bundle.mjs php-bindings/bridge`. Reference: `docs/workers/sdk-php-bindings.md`.

PHP as the handler: `php -S 127.0.0.1:8790 workers/examples/php-bindings/php/receiver.php`, then `PHP_URL=http://127.0.0.1:8790/ sh serve.sh`. The bridge's queue consumer, cron trigger (every minute) and tail handler (for `back/`) then call that script; `php/dispatch.php` calls the customer worker in `customer/`. See "Queues, cron and tail" in the reference.
