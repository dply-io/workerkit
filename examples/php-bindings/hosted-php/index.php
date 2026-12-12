<?php
// Runs one of the PHP binding demos (a fixed list, nothing from the visitor reaches the command)
// and shows its output next to its source.
$dir = getenv('DEMO_DIR') ?: '/app/workerkit/examples/php-bindings/php';
$demos = [
    'kv' => 'KV: put with a ttl and metadata, get, list, delete',
    'd1' => 'D1: create a table, insert, batch, query',
    'queues' => 'Queues: send, then watch the consumer pick them up',
    'cache' => 'Cache API: put, hit, evict, miss',
    'durable-object' => 'Durable Objects: a counter by RPC and fetch',
    'workflows' => 'Workflows: start one and poll it to completion',
    'ratelimit' => 'Rate limiting: five calls against 3 a minute',
    'analytics' => 'Analytics Engine: write a data point',
    'loader' => 'Worker Loader: run code in a sandbox with no network',
];
$name = trim(parse_url($_SERVER['REQUEST_URI'] ?? '/', PHP_URL_PATH) ?: '/', '/');
if ($name === 'health') {
    exit('ok');
}
$e = fn (string $s) => htmlspecialchars($s, ENT_QUOTES);
if ($name !== '' && ! isset($demos[$name])) {
    http_response_code(404);
}
$out = $src = '';
$ms = 0;
// Fixed one-minute windows, counted in /tmp: 10 runs a minute per visitor, 60 for everyone,
// so a crawler can't hammer the bridge. ponytail: per-container counts, fine for one instance.
function over(string $key, int $limit): bool
{
    $f = fopen(sys_get_temp_dir().'/rl-'.md5($key.'|'.intdiv(time(), 60)), 'c+');
    flock($f, LOCK_EX);
    $n = (int) stream_get_contents($f) + 1;
    ftruncate($f, 0);
    rewind($f);
    fwrite($f, (string) $n);
    fclose($f);
    return $n > $limit;
}
if (isset($demos[$name]) && (over('ip:'.($_SERVER['HTTP_CF_CONNECTING_IP'] ?? $_SERVER['REMOTE_ADDR'] ?? ''), 10) || over('all', 60))) {
    http_response_code(429);
    header('Retry-After: 60');
    exit('Too many demo runs. Try again in a minute.');
}
if (isset($demos[$name])) {
    $file = "$dir/$name.php";
    $src = (string) file_get_contents($file);
    $t = microtime(true);
    $p = proc_open([PHP_BINARY, $file], [1 => ['pipe', 'w'], 2 => ['redirect', 1]], $pipes, $dir);
    $out = stream_get_contents($pipes[1]);
    $code = proc_close($p);
    $ms = (int) ((microtime(true) - $t) * 1000);
    if ($code !== 0) {
        http_response_code(502);
    }
}
?><!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title><?= $name !== '' ? $e($name).' · ' : '' ?>PHP bindings demo · dply base</title>
<style>
:root{color-scheme:dark;--bg:#0b0c0a;--fg:#e8eae3;--mut:#8b9085;--edge:#23261f;--sig:#c6f432}
*{box-sizing:border-box}body{margin:0;background:var(--bg);color:var(--fg);font:16px/1.6 ui-sans-serif,system-ui,sans-serif}
main{max-width:1100px;margin:0 auto;padding:48px 24px}a{color:var(--sig)}h1{font-size:2.2rem;letter-spacing:-.02em;margin:.2em 0}
.eyebrow{font:12px ui-monospace,monospace;text-transform:uppercase;letter-spacing:.12em;color:var(--mut)}
ul{list-style:none;padding:0;display:grid;gap:10px;grid-template-columns:repeat(auto-fill,minmax(300px,1fr))}
li a{display:block;border:1px solid var(--edge);border-radius:10px;padding:14px 16px;text-decoration:none;color:var(--fg)}
li a:hover{border-color:var(--sig)}li b{color:var(--sig);font-family:ui-monospace,monospace}
.grid{display:grid;gap:20px;grid-template-columns:1fr 1fr}@media(max-width:800px){.grid{grid-template-columns:1fr}}
pre{background:#11130f;border:1px solid var(--edge);border-radius:10px;padding:16px;overflow:auto;font:13px/1.5 ui-monospace,monospace;margin:8px 0 0}
</style></head><body><main>
<p class="eyebrow"><a href="https://base.dply.io/demos" style="text-decoration:none">&larr; All demos</a> · dply base · bindings from PHP</p>
<?php if (isset($demos[$name])): ?>
<h1><?= $e($name) ?></h1><p><?= $e($demos[$name]) ?> · ran in <?= $ms ?> ms · <a href="/<?= $e($name) ?>">run again</a> · <a href="/">all demos</a></p>
<div class="grid"><div><p class="eyebrow">Output</p><pre><?= $e($out) ?></pre></div>
<div><p class="eyebrow">Source: <?= $e($name) ?>.php</p><pre><?= $e($src) ?></pre></div></div>
<?php else: ?>
<h1>Bindings from PHP</h1>
<p>Plain PHP calling a Worker's bindings on dply base over HTTP, through the bridge Worker and <code>workerkit/bindings</code>. Each page runs the script live and shows its source.</p>
<ul><?php foreach ($demos as $k => $d): ?><li><a href="/<?= $k ?>"><b><?= $k ?></b><br><?= $e($d) ?></a></li><?php endforeach ?></ul>
<p><a href="https://base.dply.io/bindings">All bindings</a></p>
<?php endif ?>
</main></body></html>
