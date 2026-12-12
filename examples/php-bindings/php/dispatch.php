<?php
// Mirrors examples/dispatch: call a customer worker by name through a dispatch namespace (customers--hello).
// The bridge lists the namespace in BRIDGE_DISPATCH; that runs customer code, so keep it off a public bridge.
require __DIR__.'/_client.php';

$r = $b->dispatch('DISPATCH')->get('hello')->fetch('/pricing');
show('customer hello', [$r->status, trim($r->body)]);
