<?php

namespace Workerkit\Bindings\Laravel;

/** @mixin \Workerkit\Bindings\Bindings */
class Facade extends \Illuminate\Support\Facades\Facade
{
    protected static function getFacadeAccessor(): string
    {
        return \Workerkit\Bindings\Bindings::class;
    }
}
