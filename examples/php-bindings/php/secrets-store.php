<?php
// Mirrors examples/secrets-store: read a secret and print only its length and hash prefix, never the value.
require __DIR__.'/_client.php';

$v = $b->secret('KEY')->get();
show('length, sha256[0:8]', [strlen($v), substr(hash('sha256', $v), 0, 8)]);
