<?php
// php tests/LiveTest.php : starts the example bridge on a real workerd (examples/php-bindings/serve.sh),
// runs the client and every demo against it. Needs go, python3 and WORKERD_BIN (or workerd on PATH);
// R2 needs minio on PATH. Set BRIDGE_URL and BRIDGE_TOKEN to test an already running bridge instead.
require __DIR__.'/../src/BindingsError.php';
require __DIR__.'/../src/Handles.php';
require __DIR__.'/../src/Bindings.php';

use Workerkit\Bindings\{Bindings, BindingsError};

function check(bool $ok, string $what): void { if (! $ok) { fwrite(STDERR, "FAIL: $what\n"); exit(1); } echo "ok  $what\n"; }
function wanting(callable $f, string $code, string $what): void
{
    try { $f(); } catch (BindingsError $e) { check($e->errorCode === $code, "$what ($code)"); return; }
    check(false, "$what: no error");
}

$root = dirname(__DIR__, 3);
$url = getenv('BRIDGE_URL');
$token = getenv('BRIDGE_TOKEN') ?: 'local-demo-token-0123456789';
if (! $url) {
    $port = 18470;
    $url = "http://127.0.0.1:$port";
    $p = proc_open(['sh', "$root/examples/php-bindings/serve.sh"], [['file', '/dev/null', 'r'], ['file', '/tmp/php-bindings-live.log', 'w'], ['file', '/tmp/php-bindings-live.log', 'w']], $pipes, null, ['BRIDGE_PORT' => $port, 'BRIDGE_TOKEN' => $token] + getenv());
    register_shutdown_function(function () use ($p) { proc_terminate($p); usleep(800000); proc_close($p); });
}
$b = new Bindings($url, $token, ['X-Worker' => 'php-bridge'], timeout: 20);
for ($i = 0, $up = false; $i < 90 && ! $up; $i++) {
    try { $b->bindings(); $up = true; } catch (Throwable) { usleep(500000); }
}
check($up, 'bridge is up (log: /tmp/php-bindings-live.log)');
$have = array_column($b->bindings(), 'kind', 'name');
check(($have['NOTES'] ?? '') === 'kv' && ($have['BACK'] ?? '') === 'service' && ($have['COUNTER'] ?? '') === 'do' && ! isset($have['BRIDGE_TOKEN']), 'discovery lists exposed bindings by kind');

// ---- security, over real HTTP
wanting(fn () => (new Bindings($url, 'wrong-token-wrong-token', ['X-Worker' => 'php-bridge']))->kv('NOTES')->get('a'), 'unauthorized', 'wrong token');
wanting(fn () => (new Bindings($url, null, ['X-Worker' => 'php-bridge']))->kv('NOTES')->get('a'), 'unauthorized', 'no token');
wanting(fn () => $b->kv('NOT_EXPOSED')->get('a'), 'not_exposed', 'unlisted binding');
wanting(fn () => $b->d1('NOTES')->query('select 1'), 'wrong_kind', 'kind mismatch');
wanting(fn () => $b->kv('NOTES')->put(str_repeat('k', 600), 'v'), 'bad_request', 'key over 512 bytes');
wanting(fn () => $b->kv('NOTES')->put('big', str_repeat('x', 26 * 1024 * 1024)), 'too_large', 'KV value over 25 MiB');
wanting(fn () => $b->service('BACK')->fetch('//evil.example/'), 'bad_request', 'service fetch cannot name another host');
wanting(fn () => $b->service('BACK')->rpc('secretMethod'), 'rpc_denied', 'rpc of an unlisted method');
wanting(fn () => $b->durableObject('COUNTER')->get('x')->rpc('destroy'), 'rpc_denied', 'DO rpc of an unlisted method');
wanting(fn () => $b->secret('BRIDGE_TOKEN')->get(), 'not_exposed', 'the token secret is not a binding');

// ---- per binding
$kv = $b->kv('NOTES');
$kv->put('live/1', "bin\0ary \u{e9}", ttl: 60, metadata: ['m' => 1]);
check($kv->get('live/1') === "bin\0ary \u{e9}" && $kv->getWithMetadata('live/1')['metadata'] === ['m' => 1], 'kv: binary-safe value and metadata');
check(in_array('live/1', array_column($kv->list(prefix: 'live/')['keys'], 'name'), true), 'kv: list');
$kv->delete('live/1');
check($kv->get('live/1') === null, 'kv: delete');
$kv->put('a/../b', 'dots');
check($kv->get('a/../b') === 'dots', 'kv: a key with ../ survives (keys travel in the query)');
$kv->delete('a/../b');

$srv = $b->service('BACK');
$r = $srv->fetch('/p?q=1', 'POST', 'body', ['X-Demo' => 'd'])->json();
check($r === ['method' => 'POST', 'path' => '/p', 'query' => '?q=1', 'body' => 'body', 'header' => 'd'], 'service: fetch');
check($srv->rpc('add', 2, 3) === 5, 'service: rpc');

$room = $b->durableObject('COUNTER')->get('live-'.getmypid());
check($room->rpc('hit') === 1 && $room->rpc('hit', 5) === 6 && $room->fetch('/')->json() === ['n' => 7], 'durable object: rpc and fetch');

check($b->secret('KEY')->get() === 'a-demo-secret', 'secrets store');
$lim = $b->rateLimit('LIMITER'); $k = 'k'.getmypid();
check(array_map(fn () => $lim->limit($k), [1, 2, 3, 4]) === [true, true, true, false], 'rate limit: 3 per window');
$b->analytics('HITS')->write(['home'], ['b'], [1.5]);
check(true, 'analytics: writeDataPoint accepted');
$cache = $b->cache('demo'); $cache->put('x', 'cv', ttl: 60);
check($cache->get('x') === 'cv' && $cache->delete('x') === true && $cache->get('x') === null, 'cache: put, get, delete, miss');
$b->queue('JOBS')->send(['live' => 1]);
check(true, 'queue: send accepted');
check(str_contains(json_encode($b->ai('AI')->run('@cf/meta/llama-3.1-8b-instruct', ['prompt' => 'hi'])), 'echo(local-chat)'), 'ai: run');
$id = $b->workflow('ORDER')->create(['items' => [['price' => 2, 'qty' => 2]]]);
check($id !== '' && isset($b->workflow('ORDER')->status($id)['status']), 'workflow: create and status');

$minio = trim((string) shell_exec('command -v minio')) !== '';
if ($minio) {
    $files = $b->r2('FILES');
    $files->put('live/a.txt', 'hello', contentType: 'text/plain', metadata: ['by' => 'php']);
    check($files->get('live/a.txt') === 'hello' && $files->head('live/a.txt')['size'] === 5, 'r2: put, get, head');
    $tmp = tempnam(sys_get_temp_dir(), 'r2'); file_put_contents($tmp, random_bytes(3_000_000));
    $in = fopen($tmp, 'r'); $files->put('live/big', $in); fclose($in);
    $out = fopen("$tmp.out", 'w'); $files->get('live/big', $out); fclose($out);
    check(md5_file($tmp) === md5_file("$tmp.out"), 'r2: 3 MB streamed up and down intact');
    check(in_array('live/a.txt', array_column($files->list(prefix: 'live/')['objects'], 'key'), true), 'r2: list');
    $files->delete('live/a.txt'); $files->delete('live/big');
    check($files->get('live/a.txt') === null, 'r2: delete'); unlink($tmp); unlink("$tmp.out");
} else {
    echo "skip r2 (no minio)\n";
}
// bindings whose backend this machine lacks must fail cleanly, as a binding error not a crash
wanting(fn () => $b->d1('DB')->query('select 1'), 'binding_error', 'd1 without sqld');
wanting(fn () => $b->email('EMAIL')->send(['from' => 'a@example.com', 'to' => 'b@example.com', 'subject' => 's', 'text' => 't']), 'binding_error', 'email without SMTP');

// ---- demos: each script runs against the same bridge and must exit 0 and print its marker
$demos = ['kv' => 'getWithMetadata', 'r2' => 'big round trip', 'queues' => 'consumer saw', 'cache' => 'evicted', 'service' => 'rpc add(2,3)', 'durable-object' => 'rpc hit', 'ai' => 'echo(', 'analytics' => 'written', 'ratelimit' => 'five calls', 'secrets-store' => 'length', 'workflows' => 'status'];
foreach ($demos as $name => $marker) {
    if ($name === 'r2' && ! $minio) continue;
    exec('BRIDGE_URL='.escapeshellarg($url).' BRIDGE_TOKEN='.escapeshellarg($token).' php '.escapeshellarg("$root/examples/php-bindings/php/$name.php").' 2>&1', $out, $code);
    $text = implode("\n", $out); $out = [];
    check($code === 0 && str_contains($text, $marker), "demo $name.php runs ($marker)".($code ? "\n$text" : ""));
}
check(true, 'all done');
