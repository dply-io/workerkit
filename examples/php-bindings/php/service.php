<?php
// Mirrors examples/services: fetch and RPC to a bound service (php-back).
require __DIR__.'/_client.php';

$back = $b->service('BACK');
$r = $back->fetch('/hello?x=1', 'POST', 'payload', ['X-Demo' => 'from php']);
show('fetch', [$r->status, $r->json()]);
show('rpc add(2,3)', $back->rpc('add', 2, 3));
show('rpc greet', $back->rpc('greet', 'tom'));
