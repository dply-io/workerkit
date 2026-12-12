<?php
// Shared by the demos. BRIDGE_URL / BRIDGE_TOKEN point at a bridge (default: `sh serve.sh` on this machine).
foreach (['BindingsError', 'Handles', 'Bindings'] as $f) require_once __DIR__."/../../../sdk/php-bindings/src/$f.php";

use Workerkit\Bindings\Bindings;

$url = getenv('BRIDGE_URL') ?: 'http://127.0.0.1:8787';
$local = str_contains($url, '127.0.0.1') || str_contains($url, 'localhost');
$b = new Bindings($url, getenv('BRIDGE_TOKEN') ?: 'local-demo-token-0123456789', $local ? ['X-Worker' => 'php-bridge'] : []);

function show(string $label, mixed $v): void
{
    echo str_pad($label, 22), json_encode($v, JSON_UNESCAPED_SLASHES), "\n";
}
