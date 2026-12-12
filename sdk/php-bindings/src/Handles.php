<?php

namespace Workerkit\Bindings;

/** One binding: $kind and $name build the URL, $b makes the call. */
abstract class Handle
{
    protected string $kind;

    public function __construct(protected Bindings $b, protected string $name) {}

    protected function path(string $op): string
    {
        return "/v1/{$this->kind}/".rawurlencode($this->name)."/$op";
    }

    protected function post(string $op, array $body = [], array $query = []): mixed
    {
        return $this->b->json('POST', $this->path($op), $query, $body);
    }

    /** Raw answer; a 404 not_found is null, any other failure throws. @return array{0:array<string,string>,1:string}|null */
    protected function bytes(string $op, array $query, mixed $sink = null): ?array
    {
        [$status, $h, $raw] = $this->b->raw('GET', $this->path($op), $query, null, [], $sink);
        if ($status === 200) {
            return [$h, $raw];
        }
        try { Bindings::value($status, $raw); } catch (BindingsError $e) { if ($e->errorCode === 'not_found') { return null; } throw $e; }
        throw new BindingsError('bad_response', "HTTP $status", $status);
    }

    protected static function meta(array $h): ?array
    {
        return isset($h['x-meta']) ? json_decode($h['x-meta'], true) : null;
    }

    protected function upload(string $op, array $query, mixed $body, array $headers = []): mixed
    {
        [$status, , $raw] = $this->b->raw('POST', $this->path($op), $query, $body, $headers);

        return Bindings::value($status, $raw);
    }

    protected static function metaHeader(?array $metadata): array
    {
        return $metadata === null ? [] : ['X-Meta' => json_encode($metadata, JSON_THROW_ON_ERROR)];
    }
}

class Kv extends Handle
{
    protected string $kind = 'kv';

    public function get(string $key): ?string
    {
        return $this->bytes('get', ['key' => $key])[1] ?? null;
    }

    /** @return array{value:string,metadata:?array}|null */
    public function getWithMetadata(string $key): ?array
    {
        $r = $this->bytes('get', ['key' => $key]);

        return $r === null ? null : ['value' => $r[1], 'metadata' => self::meta($r[0])];
    }

    /** @param int|null $ttl seconds (at least 60); $expiration a unix time; $metadata up to 1 KB of JSON */
    public function put(string $key, string $value, ?int $ttl = null, ?int $expiration = null, ?array $metadata = null): void
    {
        $this->upload('put', ['key' => $key, 'ttl' => $ttl, 'expiration' => $expiration], $value, self::metaHeader($metadata));
    }

    public function delete(string $key): void
    {
        $this->post('delete', [], ['key' => $key]);
    }

    /** @return array{keys:list<array>,list_complete:bool,cursor?:string} */
    public function list(?string $prefix = null, int $limit = 100, ?string $cursor = null): array
    {
        return $this->b->json('GET', $this->path('list'), ['prefix' => $prefix, 'limit' => $limit, 'cursor' => $cursor]);
    }
}

class R2 extends Handle
{
    protected string $kind = 'r2';

    /** @param string|resource $body a string, or an open stream (a file) that is uploaded without loading it */
    public function put(string $key, mixed $body, ?string $contentType = null, ?array $metadata = null): array
    {
        return $this->upload('put', ['key' => $key], $body, self::metaHeader($metadata) + ($contentType ? ['Content-Type' => $contentType] : []));
    }

    /** The object's bytes, or null if missing. With $sink (an open stream) they are written there and '' is returned. */
    public function get(string $key, mixed $sink = null): ?string
    {
        return $this->bytes('get', ['key' => $key], $sink)[1] ?? null;
    }

    public function head(string $key): ?array
    {
        try { return $this->b->json('GET', $this->path('head'), ['key' => $key]); } catch (BindingsError $e) { if ($e->errorCode === 'not_found') { return null; } throw $e; }
    }

    public function delete(string $key): void
    {
        $this->post('delete', [], ['key' => $key]);
    }

    /** @return array{objects:list<array>,truncated:bool,cursor:?string,delimitedPrefixes:list<string>} */
    public function list(?string $prefix = null, ?string $delimiter = null, int $limit = 100, ?string $cursor = null): array
    {
        return $this->b->json('GET', $this->path('list'), ['prefix' => $prefix, 'delimiter' => $delimiter, 'limit' => $limit, 'cursor' => $cursor]);
    }
}

class D1 extends Handle
{
    protected string $kind = 'd1';

    /** Rows as a list of associative arrays. Params are strings, numbers, booleans or null. */
    public function query(string $sql, array $params = []): array
    {
        return $this->post('query', ['sql' => $sql, 'params' => $params, 'mode' => 'all'])['results'];
    }

    public function first(string $sql, array $params = []): ?array
    {
        return $this->post('query', ['sql' => $sql, 'params' => $params, 'mode' => 'first']);
    }

    /** Runs a write; returns the meta (changes, last_row_id ...). */
    public function run(string $sql, array $params = []): array
    {
        return $this->post('query', ['sql' => $sql, 'params' => $params, 'mode' => 'run'])['meta'] ?? [];
    }

    /** Rows as lists of values. */
    public function raw(string $sql, array $params = []): array
    {
        return $this->post('query', ['sql' => $sql, 'params' => $params, 'mode' => 'raw']);
    }

    /** @param list<array{0:string,1?:array}|string> $statements each 'sql' or ['sql', [params]]; one transaction */
    public function batch(array $statements): array
    {
        $s = array_map(fn ($x) => is_string($x) ? ['sql' => $x] : ['sql' => $x[0], 'params' => $x[1] ?? []], $statements);

        return $this->post('batch', ['statements' => $s]);
    }

    /** Several statements separated by newlines, no params. */
    public function exec(string $sql): array
    {
        return $this->post('exec', ['sql' => $sql]);
    }
}

class Queue extends Handle
{
    protected string $kind = 'queue';

    public function send(mixed $body, ?int $delaySeconds = null): void
    {
        $this->post('send', ['body' => $body, 'delaySeconds' => $delaySeconds]);
    }

    /** @param list<mixed> $bodies */
    public function sendBatch(array $bodies, ?int $delaySeconds = null): int
    {
        return $this->post('sendBatch', ['messages' => array_map(fn ($b) => ['body' => $b], array_values($bodies)), 'delaySeconds' => $delaySeconds]);
    }
}

class Cache extends Handle
{
    protected string $kind = 'cache';

    public function get(string $key): ?string
    {
        return $this->bytes('get', ['key' => $key])[1] ?? null;
    }

    public function put(string $key, string $value, int $ttl = 60, ?string $contentType = null): void
    {
        $this->upload('put', ['key' => $key, 'ttl' => $ttl], $value, $contentType ? ['Content-Type' => $contentType] : []);
    }

    /** @return bool whether it was cached */
    public function delete(string $key): bool
    {
        return $this->post('delete', [], ['key' => $key]);
    }
}

/** What a request to a service, Durable Object or the browser binding answers. */
class Response
{
    /** @param array<string,string> $headers lower-case names */
    public function __construct(public readonly int $status, public readonly array $headers, public readonly string $body) {}

    public function json(): mixed { return json_decode($this->body, true, 512, JSON_THROW_ON_ERROR); }
    public function ok(): bool { return $this->status >= 200 && $this->status < 300; }
}

/** Fetch and RPC to a service binding (or the browser binding: fetch only). */
class Service extends Handle
{
    public function __construct(Bindings $b, protected string $kind, string $name, protected array $extra = [])
    {
        parent::__construct($b, $name);
    }

    /**
     * Request $path (starting with /, query allowed) of the bound service. The bridge never forwards your
     * Authorization; send headers the service needs as $headers (forwarded under their own names).
     * @param string|null $body
     */
    public function fetch(string $path = '/', string $method = 'GET', ?string $body = null, array $headers = []): Response
    {
        $fwd = [];
        foreach ($headers as $k => $v) {
            $fwd[in_array(strtolower($k), ['content-type', 'accept'], true) ? $k : "X-Fwd-$k"] = $v;
        }
        [$status, $h, $raw] = $this->b->raw('POST', $this->path('fetch'), ['path' => $path, 'method' => $method] + $this->extra, $body ?? '', $fwd);
        if (isset($h['x-bridge-error'])) {
            Bindings::value($status, $raw); // the bridge refused, the service did not answer
        }

        return new Response($status, $h, $raw);
    }

    /** Call a method of the bound service's entrypoint (RPC). Arguments and result must be JSON. */
    public function rpc(string $method, mixed ...$args): mixed
    {
        return $this->b->json('POST', $this->path('rpc'), ['method' => $method] + $this->extra, ['args' => $args]);
    }
}

/** A dispatch namespace: `->get('acme')` is the customer worker of that name (fetch only; the bridge must list the binding in BRIDGE_DISPATCH). */
class Dispatch extends Handle
{
    protected string $kind = 'dispatch';

    public function get(string $worker): Service
    {
        return new Service($this->b, 'dispatch', $this->name, ['worker' => $worker]);
    }
}

/**
 * A Worker Loader: runs source you hand it in its own isolate. The code is treated as untrusted: the bridge gives it no
 * bindings (there is no way to pass any), no network, and caps it at 16 modules / 1 MiB of source / 1 MiB of answer.
 * The binding must be in BRIDGE_BINDINGS and BRIDGE_LOADERS. `get()` only describes the worker; the first `fetch()` loads it.
 */
class Loader extends Handle
{
    protected string $kind = 'loader';

    /** @param array<string,string> $modules module name (ends in .js or .mjs) => ES module source */
    public function get(string $id, string $mainModule, array $modules, string $compatibilityDate = '2025-01-01'): LoadedWorker
    {
        return new LoadedWorker($this->b, $this->name, compact('id', 'mainModule', 'modules', 'compatibilityDate'));
    }
}

/** Worker code behind a Loader: ->fetch() runs one request through it. */
class LoadedWorker extends Handle
{
    protected string $kind = 'loader';

    /** @param array{id:string,mainModule:string,modules:array<string,string>,compatibilityDate:string} $code */
    public function __construct(Bindings $b, string $name, private array $code)
    {
        parent::__construct($b, $name);
    }

    /** Headers go to the loaded code as given (never your Authorization). A refusal by the bridge is a BindingsError; the code's own errors are a Response. */
    public function fetch(string $path = '/', string $method = 'GET', ?string $body = null, array $headers = []): Response
    {
        $fwd = [];
        foreach ($headers as $k => $v) {
            $fwd["X-Fwd-$k"] = $v;
        }
        $payload = ['modules' => (object) $this->code['modules']] + $this->code + ($body === null ? [] : ['body' => $body]);
        [$status, $h, $raw] = $this->b->raw('POST', $this->path('fetch'), ['path' => $path, 'method' => $method], json_encode($payload, JSON_THROW_ON_ERROR | JSON_UNESCAPED_SLASHES), ['Content-Type' => 'application/json'] + $fwd);
        if (isset($h['x-bridge-error'])) {
            Bindings::value($status, $raw);
        }

        return new Response($status, $h, $raw);
    }
}

/** A Durable Object namespace: `->get('room-1')` is the object with that name. */
class DurableObject extends Handle
{
    protected string $kind = 'do';

    public function get(string $name): Service
    {
        return new Service($this->b, 'do', $this->name, ['name' => $name]);
    }
}

class Ai extends Handle
{
    protected string $kind = 'ai';

    public function run(string $model, array $inputs = [], array $options = []): mixed
    {
        return $this->post('run', ['model' => $model, 'inputs' => $inputs, 'options' => $options ?: new \stdClass]);
    }
}

class Analytics extends Handle
{
    protected string $kind = 'analytics';

    /** @param list<string> $indexes at most one; @param list<string> $blobs @param list<int|float> $doubles */
    public function write(array $indexes = [], array $blobs = [], array $doubles = []): void
    {
        $this->post('write', ['indexes' => $indexes, 'blobs' => $blobs, 'doubles' => $doubles]);
    }
}

class RateLimit extends Handle
{
    protected string $kind = 'ratelimit';

    /** @return bool true when the call is within the limit */
    public function limit(string $key): bool
    {
        return $this->post('limit', ['key' => $key])['success'];
    }
}

class Secret extends Handle
{
    protected string $kind = 'secret';

    public function get(): string
    {
        return $this->b->json('GET', $this->path('get'));
    }
}

class Email extends Handle
{
    protected string $kind = 'email';

    /** @param array{from:string|array,to:string|array,subject:string,text?:string,html?:string,cc?:mixed,bcc?:mixed,replyTo?:mixed,headers?:array} $message */
    public function send(array $message): mixed
    {
        return $this->post('send', $message);
    }
}

class Workflow extends Handle
{
    protected string $kind = 'workflow';

    /** @return string the new instance's id */
    public function create(mixed $params = null, ?string $id = null): string
    {
        return $this->post('create', ['params' => $params, 'id' => $id])['id'];
    }

    public function status(string $id): array
    {
        return $this->b->json('GET', $this->path('status'), ['id' => $id]);
    }

    public function sendEvent(string $id, string $type, mixed $payload = null): void
    {
        $this->post('event', ['type' => $type, 'payload' => $payload], ['id' => $id]);
    }

    /** @param string $action pause, resume, terminate or restart */
    public function control(string $id, string $action): void
    {
        $this->post('control', [], ['id' => $id, 'action' => $action]);
    }
}

class Vectorize extends Handle
{
    protected string $kind = 'vectorize';

    public function describe(): mixed { return $this->post('describe'); }
    public function query(array $vector, array $options = []): mixed { return $this->post('query', ['args' => [$vector, $options ?: new \stdClass]]); }
    public function insert(array $vectors): mixed { return $this->post('insert', ['args' => [$vectors]]); }
    public function upsert(array $vectors): mixed { return $this->post('upsert', ['args' => [$vectors]]); }
    public function getByIds(array $ids): mixed { return $this->post('getByIds', ['args' => [$ids]]); }
    public function deleteByIds(array $ids): mixed { return $this->post('deleteByIds', ['args' => [$ids]]); }
}
