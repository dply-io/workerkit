<?php
// Mirrors examples/queue-jobs: send and sendBatch to a queue; the example's consumer logs each message in the LOG KV.
require __DIR__.'/_client.php';

$jobs = $b->queue('JOBS');
$run = bin2hex(random_bytes(4)); // this run's messages only; the consumer keeps each for an hour
$jobs->send(['n' => 1, 'run' => $run]);
$jobs->sendBatch([['n' => 2, 'run' => $run], ['n' => 3, 'run' => $run]]);
$log = $b->kv('LOG');
for ($i = 0, $seen = []; $i < 20 && count($seen) < 3; $i++) {
    usleep(500000);
    $seen = array_column($log->list(prefix: "job:$run:")['keys'], 'name');
}
$bodies = array_map(fn ($k) => json_decode($log->get($k), true)['n'], $seen);
sort($bodies);
show('consumer saw', $bodies);
foreach ($seen as $k) { $log->delete($k); }
