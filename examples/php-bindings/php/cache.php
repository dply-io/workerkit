<?php
// Mirrors examples/cache-api: store a response body for a while, read it back, evict it.
require __DIR__.'/_client.php';

$cache = $b->cache('demo');
$cache->put('slow?n=1', '{"made":"just now"}', ttl: 60, contentType: 'application/json');
show('hit', $cache->get('slow?n=1'));
show('evicted', $cache->delete('slow?n=1'));
show('miss', $cache->get('slow?n=1'));
