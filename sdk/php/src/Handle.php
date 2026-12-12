<?php

namespace Workerkit\Actors;

class Handle
{
    public function __construct(private Client $client, private string $name, private array $key) {}

    private function root(): string
    {
        return '/actors/'.rawurlencode($this->name).'/'.rawurlencode(json_encode(array_values($this->key)));
    }

    /** Call an action over HTTP; returns the action's decoded return value. */
    public function action(string $name, mixed ...$args): mixed
    {
        return $this->client->post($this->root().'/action/'.rawurlencode($name), ['args' => $args]);
    }

    /** Put a message on the actor's queue. With $waitMs > 0 it blocks until a consumer completes it and returns that value. */
    public function send(string $queue, mixed $body, int $waitMs = 0): mixed
    {
        $b = ['body' => $body];
        if ($waitMs > 0) {
            $b['wait'] = $waitMs;
        }

        return $this->client->post($this->root().'/queue/'.rawurlencode($queue), $b);
    }
}
