<?php

namespace Workerkit\Bindings;

/**
 * The PHP end of the bridge's other direction: the bridge Worker posts queue batches, cron ticks and tail
 * events to a URL of yours (its PHP_URL var) with the bridge token as the bearer. Put this behind that URL:
 *
 *   (new Receiver($token, [
 *       'queue'     => fn (array $batch) => ...,   // ['queue' => name, 'messages' => [['id','body','timestamp','attempts']]]
 *       'scheduled' => fn (array $tick) => ...,    // ['cron' => '* * * * *', 'scheduledTime' => ms]
 *       'tail'      => fn (array $t) => ...,       // ['events' => [['scriptName','outcome','url','status','logs','exceptions']]]
 *   ]))->serve();
 *
 * A queue handler may return ['retry' => [message ids]] to retry just those; any exception answers 500, and
 * the bridge retries the whole batch. Without a handler for a type the call is refused (404).
 */
class Receiver
{
    /** @param array<string,callable> $handlers */
    public function __construct(private string $token, private array $handlers)
    {
    }

    /** @return array{0:int,1:array} status and JSON answer, for tests and frameworks */
    public function handle(string $method, ?string $authorization, string $body): array
    {
        if (strlen($this->token) < 16 || ! preg_match('/^Bearer (.+)$/i', $authorization ?? '', $m) || ! hash_equals($this->token, $m[1])) {
            return [401, ['ok' => false, 'error' => 'unauthorized']];
        }
        $event = json_decode($body, true);
        $fn = is_array($event) ? ($this->handlers[$event['type'] ?? ''] ?? null) : null;
        if ($method !== 'POST' || $fn === null) {
            return [404, ['ok' => false, 'error' => 'no handler']];
        }
        try {
            $r = $fn($event);
        } catch (\Throwable $e) {
            return [500, ['ok' => false, 'error' => $e->getMessage()]];
        }

        return [200, ['ok' => true] + (is_array($r) ? $r : [])];
    }

    /** Answer the current request (php-fpm, php -S). */
    public function serve(): never
    {
        [$status, $out] = $this->handle($_SERVER['REQUEST_METHOD'] ?? 'GET', $_SERVER['HTTP_AUTHORIZATION'] ?? null, (string) file_get_contents('php://input'));
        http_response_code($status);
        header('Content-Type: application/json');
        echo json_encode($out);
        exit;
    }
}
