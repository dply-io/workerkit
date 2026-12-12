<?php
// php tests/BindingsTest.php : no framework, a fake transport records the request. Request shapes only;
// tests/LiveTest.php runs the same client against a real workerd.
require __DIR__.'/../src/BindingsError.php';
require __DIR__.'/../src/Handles.php';
require __DIR__.'/../src/Bindings.php';

use Workerkit\Bindings\{Bindings, BindingsError};

function check(bool $ok, string $what): void { if (! $ok) { fwrite(STDERR, "FAIL: $what\n"); exit(1); } echo "ok  $what\n"; }

$seen = [];
$answer = [200, [], '{"ok":true,"value":true}'];
$b = new Bindings('http://x/', 'tok', ['X-Worker' => 'w'], transport: function ($m, $url, $h, $body, $sink) use (&$seen, &$answer) {
    $seen = compact('m', 'url', 'h', 'body'); return $answer;
});

$b->kv('NOTES')->put('a/b c', 'v', ttl: 60, metadata: ['n' => 1]);
check($seen['m'] === 'POST' && $seen['url'] === 'http://x/v1/kv/NOTES/put?key=a%2Fb%20c&ttl=60', 'kv put: key and ttl in the query, encoded');
check($seen['body'] === 'v' && $seen['h']['X-Meta'] === '{"n":1}' && $seen['h']['Authorization'] === 'Bearer tok' && $seen['h']['X-Worker'] === 'w', 'kv put: raw body, metadata header, bearer, extra header');
check($seen['h']['Content-Type'] === 'application/octet-stream', 'raw bodies get a content type');
check(! str_contains($seen['url'], 'tok'), 'token is never in the URL');

$answer = [404, [], '{"ok":false,"error":{"code":"not_found","message":"no such key"}}'];
check($b->kv('NOTES')->get('zz') === null, 'kv get of a missing key is null');
$answer = [200, ['x-meta' => '{"a":1}'], 'val'];
check($b->kv('NOTES')->getWithMetadata('k') === ['value' => 'val', 'metadata' => ['a' => 1]], 'kv getWithMetadata');

$answer = [200, [], '{"ok":true,"value":{"results":[{"id":1}],"meta":{"changes":0}}}'];
check($b->d1('DB')->query('select * from t where id = ?', [1]) === [['id' => 1]], 'd1 query returns rows');
check($seen['body'] === '{"sql":"select * from t where id = ?","params":[1],"mode":"all"}', 'd1 query body');
$b->d1('DB')->batch(['delete from t', ['insert into t values (?)', [2]]]);
check($seen['body'] === '{"statements":[{"sql":"delete from t"},{"sql":"insert into t values (?)","params":[2]}]}', 'd1 batch body');

$answer = [200, [], '{"ok":true,"value":true}'];
$b->queue('JOBS')->send(['n' => 1], delaySeconds: 5);
check(str_ends_with($seen['url'], '/v1/queue/JOBS/send') && $seen['body'] === '{"body":{"n":1},"delaySeconds":5}', 'queue send');

$answer = [200, [], '{"ok":true,"value":{"key":"a.txt"}}'];
$h = fopen('php://memory', 'w+'); fwrite($h, 'file'); rewind($h);
$b->r2('FILES')->put('a.txt', $h, contentType: 'text/plain');
check(is_resource($seen['body']) && $seen['h']['Content-Type'] === 'text/plain', 'r2 put passes a stream through');

$answer = [200, ['content-type' => 'application/json'], '{"n":1}'];
$r = $b->durableObject('COUNTER')->get('c1')->fetch('/x?y=1', 'PUT', 'b', ['X-Demo' => 'd']);
check($seen['url'] === 'http://x/v1/do/COUNTER/fetch?path=%2Fx%3Fy%3D1&method=PUT&name=c1' && $seen['h']['X-Fwd-X-Demo'] === 'd' && $r->json() === ['n' => 1], 'do fetch: path, method, name, forwarded header');
$answer = [200, [], '{"ok":true,"value":5}'];
check($b->service('BACK')->rpc('add', 2, 3) === 5 && $seen['body'] === '{"args":[2,3]}', 'service rpc');

$answer = [403, ['x-bridge-error' => '1'], '{"ok":false,"error":{"code":"not_exposed","message":"nope"}}'];
try { $b->service('BACK')->fetch('/'); check(false, 'bridge error thrown'); } catch (BindingsError $e) { check($e->errorCode === 'not_exposed' && $e->status === 403, 'a bridge refusal on fetch is a BindingsError'); }
$answer = [403, [], 'the service said no'];
check($b->service('BACK')->fetch('/')->status === 403, "the service's own 403 is a Response");
$answer = [401, [], '{"ok":false,"error":{"code":"unauthorized","message":"bad"}}'];
try { $b->kv('N')->delete('k'); check(false, 'thrown'); } catch (BindingsError $e) { check($e->errorCode === 'unauthorized', 'error code mapped'); }
$answer = [502, [], '<html>proxy</html>'];
try { $b->kv('N')->delete('k'); check(false, 'thrown'); } catch (BindingsError $e) { check($e->errorCode === 'bad_response', 'non-bridge answer is bad_response'); }
