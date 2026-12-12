<?php
// Mirrors examples/browser-shot: ask the browser binding for a session. Needs Chromium behind the engine.
require __DIR__.'/_client.php';

$r = $b->browser('BROWSER')->fetch('/v1/acquire', 'POST');
show('acquire', [$r->status, $r->body]);
