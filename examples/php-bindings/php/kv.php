<?php
// Mirrors examples/kv-notes: put with a ttl and metadata, get, list by prefix, delete.
require __DIR__.'/_client.php';

$notes = $b->kv('NOTES');
$notes->put('n/a1', 'hello', ttl: 3600, metadata: ['at' => time()]);
$notes->put('n/a2', 'world');
show('get', $notes->get('n/a1'));
show('getWithMetadata', $notes->getWithMetadata('n/a1'));
show('list prefix n/', array_column($notes->list(prefix: 'n/')['keys'], 'name'));
$notes->delete('n/a1');
show('after delete', $notes->get('n/a1'));
$notes->delete('n/a2');
