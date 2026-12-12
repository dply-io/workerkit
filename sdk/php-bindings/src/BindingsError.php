<?php

namespace Workerkit\Bindings;

/** The bridge refused or a binding failed. `errorCode`: unauthorized, not_exposed, not_found, too_large, binding_error, transport ... */
class BindingsError extends \RuntimeException
{
    public function __construct(public readonly string $errorCode, string $message, public readonly int $status = 0)
    {
        parent::__construct("$errorCode: $message", $status);
    }
}
