<?php

namespace Workerkit\Actors;

/**
 * Client for the workerkit actors HTTP API. Local: `new Client('http://127.0.0.1:8100', headers: ['X-Worker' => 'actors-chat'])`.
 * Hosted: `new Client('https://actors.workers.base.dply.io/v1/<worker>', token: $token)`.
 * The token goes as a Bearer header, never in the URL.
 */
class Client
{
    /** @var callable(string $url, array $headers, string $body): array{0:int,1:string} */
    private $transport;

    /** @param array<string,string> $headers extra headers on every call; $transport replaces curl (tests) */
    public function __construct(
        private string $url,
        private ?string $token = null,
        private array $headers = [],
        private int $timeout = 30,
        ?callable $transport = null,
    ) {
        $this->url = rtrim($url, '/');
        $this->transport = $transport ?? $this->curl(...);
    }

    public function actor(string $name): Definition
    {
        return new Definition($this, $name);
    }

    /** @internal POST JSON, return the decoded `value` of the actor protocol answer. */
    public function post(string $path, array $body): mixed
    {
        $headers = $this->headers + ['Content-Type' => 'application/json'];
        if ($this->token !== null && $this->token !== '') {
            $headers['Authorization'] = 'Bearer '.$this->token;
        }
        [$status, $raw] = ($this->transport)($this->url.$path, $headers, json_encode($body, JSON_THROW_ON_ERROR));
        $r = json_decode($raw, true);
        if (! is_array($r) || ! array_key_exists('ok', $r)) {
            throw new ActorError('bad_response', "HTTP $status, not the actor protocol", null, $status);
        }
        if (! $r['ok']) {
            $e = $r['error'] ?? [];
            throw new ActorError($e['code'] ?? 'error', $e['message'] ?? 'error', $e['metadata'] ?? null, $status);
        }

        return $r['value'] ?? null;
    }

    private function curl(string $url, array $headers, string $body): array
    {
        $h = [];
        foreach ($headers as $k => $v) {
            $h[] = "$k: $v";
        }
        $ch = curl_init($url);
        curl_setopt_array($ch, [CURLOPT_POST => true, CURLOPT_POSTFIELDS => $body, CURLOPT_HTTPHEADER => $h,
            CURLOPT_RETURNTRANSFER => true, CURLOPT_TIMEOUT => $this->timeout]);
        $raw = curl_exec($ch);
        if ($raw === false) {
            $err = curl_error($ch);
            throw new ActorError('transport', $err);
        }

        return [curl_getinfo($ch, CURLINFO_RESPONSE_CODE), $raw];
    }
}
