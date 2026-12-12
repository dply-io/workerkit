<?php

namespace Workerkit\Actors;

/** An actor definition: the name given to `setup({use: {name: ...}})`. */
class Definition
{
    public function __construct(private Client $client, private string $name) {}

    /** Creates the actor on first use. The key is a list of strings, or one string. */
    public function getOrCreate(string|array $key = []): Handle
    {
        return new Handle($this->client, $this->name, (array) $key);
    }
}
