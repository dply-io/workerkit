<?php
// Mirrors examples/ratelimit-api: 3 requests per key per minute.
require __DIR__.'/_client.php';

$limiter = $b->rateLimit('LIMITER');
$key = 'demo-'.getmypid();
show('five calls', array_map(fn () => $limiter->limit($key), range(1, 5)));
