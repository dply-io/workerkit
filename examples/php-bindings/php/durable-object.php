<?php
// Mirrors examples/do-counter: one Durable Object per name, by fetch and by RPC.
require __DIR__.'/_client.php';

$room = $b->durableObject('COUNTER')->get('php-demo');
show('rpc hit', $room->rpc('hit'));
show('rpc hit by 10', $room->rpc('hit', 10));
show('fetch', $room->fetch('/')->json());
show('other object', $b->durableObject('COUNTER')->get('php-other')->rpc('hit'));
