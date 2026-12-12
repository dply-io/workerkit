# workerkit/actors (PHP)

Call workerkit actors from PHP or Laravel: actions and queue sends over HTTP. Needs `ext-curl` and `ext-json`, nothing else.

```php
use Workerkit\Actors\Client;

$c = new Client('https://actors.workers.base.dply.io/v1/actors-chat', token: $token);
// local workerkit: new Client('http://127.0.0.1:8100', headers: ['X-Worker' => 'actors-chat'])
$room = $c->actor('chat')->getOrCreate('lobby');       // key: a string or a list of strings
$msg  = $room->action('say', 'ann', 'hi');              // decoded return value
$room->send('jobs', ['n' => 1], waitMs: 5000);          // queue message; waits for the consumer's complete(value)
```

Errors are `ActorError` (`->errorCode`, `->metadata`). WebSockets are not in this client: use the JS, Go or Rust SDK for live events.

Test: `composer test` (or `php tests/ClientTest.php`).
