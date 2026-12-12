# workerkit/bindings (PHP)

Call a Worker's bindings (KV, R2, D1, Queues, Cache, services, Durable Objects, AI, ...) from PHP or Laravel over HTTP, through the bridge Worker in `workers/bridge`. Needs `ext-curl` and `ext-json`, nothing else.

```php
use Workerkit\Bindings\Bindings;

$b = new Bindings('https://bridge.example.workers.dev', token: $token);
$b->kv('NOTES')->put('k', 'v', ttl: 60);
$b->r2('FILES')->put('a.txt', fopen('a.txt', 'r'));
$b->d1('DB')->query('select * from users where id = ?', [$id]);
$b->queue('JOBS')->send(['order' => 42]);
```

The other direction (queue, cron and tail events posted to a PHP `Receiver`), the security model and the support table: `docs/workers/sdk-php-bindings.md`. Demos: `workers/examples/php-bindings/php`.

Tests: `php tests/BindingsTest.php` (request shapes, no network) and `php tests/LiveTest.php` (starts the example bridge on a real workerd: needs go, python3 and `WORKERD_BIN`; minio on PATH adds R2). `composer test` runs both.
