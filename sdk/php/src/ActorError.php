<?php

namespace Workerkit\Actors;

/** An error from an actor (`UserError`, unknown action, ...) or from the gateway. */
class ActorError extends \RuntimeException
{
    public function __construct(public readonly string $errorCode, string $message, public readonly mixed $metadata = null, int $status = 0)
    {
        parent::__construct($errorCode.': '.$message, $status);
    }
}
