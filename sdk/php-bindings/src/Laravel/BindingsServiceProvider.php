<?php

namespace Workerkit\Bindings\Laravel;

use Illuminate\Support\ServiceProvider;
use Workerkit\Bindings\Bindings;

/** config/services.php: 'workerkit' => ['url' => env('WORKERKIT_BRIDGE_URL'), 'token' => env('WORKERKIT_BRIDGE_TOKEN')] */
class BindingsServiceProvider extends ServiceProvider
{
    public function register(): void
    {
        $this->app->singleton(Bindings::class, fn ($app) => new Bindings(
            $app['config']['services.workerkit.url'],
            $app['config']['services.workerkit.token'],
            $app['config']['services.workerkit.headers'] ?? [],
        ));
    }
}
