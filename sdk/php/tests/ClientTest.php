<?php
// php tests/ClientTest.php : no framework, a fake transport records the request.
require __DIR__.'/../src/ActorError.php';
foreach (['Client','Definition','Handle'] as $f) require __DIR__."/../src/$f.php";

use Workerkit\Actors\{ActorError, Client};

function check(bool $ok, string $what): void { if (! $ok) { fwrite(STDERR, "FAIL: $what\n"); exit(1); } echo "ok  $what\n"; }

$seen = [];
$answer = '{"ok":true,"value":{"id":1}}';
$c = new Client('http://x/v1/chat/', 'tok', ['X-Worker' => 'w'], transport: function ($url, $h, $body) use (&$seen, &$answer) {
    $seen = compact('url', 'h', 'body'); return [200, $answer];
});

$room = $c->actor('chat')->getOrCreate('lobby');
$v = $room->action('say', 'ann', 'hi');
check($seen['url'] === 'http://x/v1/chat/actors/chat/%5B%22lobby%22%5D/action/say', 'action url, key as JSON array');
check($seen['body'] === '{"args":["ann","hi"]}', 'action body');
check($seen['h']['Authorization'] === 'Bearer tok' && $seen['h']['X-Worker'] === 'w', 'bearer token and extra header');
check($v === ['id' => 1], 'returns value');

$room->send('jobs', ['n' => 1], 500);
check(str_ends_with($seen['url'], '/queue/jobs') && $seen['body'] === '{"body":{"n":1},"wait":500}', 'send with wait');
$c->actor('chat')->getOrCreate()->action('history');
check(str_contains($seen['url'], '/actors/chat/%5B%5D/'), 'empty key is []');
check(str_contains($seen['body'], '"args":[]'), 'no args is an empty list');

$answer = '{"ok":false,"error":{"code":"actor_not_found","message":"nope"}}';
try { $room->action('x'); check(false, 'error thrown'); } catch (ActorError $e) { check($e->errorCode === 'actor_not_found', 'actor error mapped'); }
$answer = '<html>proxy</html>';
try { $room->action('x'); check(false, 'bad response thrown'); } catch (ActorError $e) { check($e->errorCode === 'bad_response', 'non-protocol answer is bad_response'); }
