<?php
// The PHP end of the bridge's other direction. Serve it (php -S 127.0.0.1:8790 receiver.php) and start the bridge with
// PHP_URL=http://127.0.0.1:8790/ : the bridge's queue consumer, cron trigger and tail handler then call this script,
// which records what it got in the LOG KV (read it back with the kv and queues demos).
require __DIR__.'/_client.php';
require_once __DIR__.'/../../../sdk/php-bindings/src/Receiver.php';

use Workerkit\Bindings\Receiver;

$log = $b->kv('LOG');
(new Receiver(getenv('BRIDGE_TOKEN') ?: 'local-demo-token-0123456789', [
    'queue' => function (array $batch) use ($log) {
        foreach ($batch['messages'] as $m) {
            $log->put('job:'.($m['body']['run'] ?? '-').':'.$m['id'], json_encode(($m['body'] ?? []) + ['via' => 'php']), ttl: 3600);
        }
    },
    'scheduled' => fn (array $tick) => $log->put("cron:{$tick['scheduledTime']}", json_encode($tick), ttl: 3600),
    'tail' => function (array $t) use ($log) {
        foreach ($t['events'] as $e) {
            $log->put("tail:{$e['eventTimestamp']}:".bin2hex(random_bytes(2)), json_encode($e), ttl: 3600);
        }
    },
]))->serve();
