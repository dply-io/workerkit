<?php
// Worker Loader from PHP: run source in its own isolate. The bridge hands it no bindings and no network.
// Needs the loader in BRIDGE_BINDINGS and BRIDGE_LOADERS. The same two scripts as examples/loader-sandbox, go-loader and rust-loader.
require __DIR__.'/_client.php';

$hello = $b->loader('LOADER')->get('hello-v1', 'main.js', ['main.js' => "export default { fetch() { return new Response('hello from a sandbox'); } }"]);
$net = $b->loader('LOADER')->get('net-v1', 'main.js', ['main.js' => "export default { async fetch() { try { await fetch('https://example.com/'); return new Response('reached the internet'); } catch (e) { return new Response('blocked: ' + e.message); } } }"]);
show('hello', [$hello->fetch('/')->status, $hello->fetch('/')->body]);
$r = $net->fetch('/')->body;
// The sandbox is meant to have no network, so "blocked" is the right answer here.
show('internet (should be blocked)', str_starts_with($r, 'blocked:') ? 'blocked ✓ the sandboxed code has no network access' : $r);
