<?php

namespace Workerkit\Bindings;

/**
 * Client for the workerkit bridge Worker (workers/bridge). Needs ext-curl and ext-json.
 *
 *   $b = new Bindings('https://bridge.example.workers.dev', token: $token);
 *   $b->kv('NOTES')->put('k', 'v', ttl: 60);
 *   // local workerkit: new Bindings('http://127.0.0.1:8787', token: $t, headers: ['X-Worker' => 'php-bridge'])
 *
 * The token goes as a Bearer header, never in the URL.
 */
class Bindings
{
    /** @var callable(string $method, string $url, array $headers, mixed $body, mixed $sink): array{0:int,1:array<string,string>,2:string} */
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

    public function kv(string $name): Kv { return new Kv($this, $name); }
    public function r2(string $name): R2 { return new R2($this, $name); }
    public function d1(string $name): D1 { return new D1($this, $name); }
    public function queue(string $name): Queue { return new Queue($this, $name); }
    public function cache(string $name): Cache { return new Cache($this, $name); }
    public function service(string $name): Service { return new Service($this, 'service', $name); }
    /** A Worker's [assets] binding is a fetcher: ->fetch('/index.html'). Needs the binding in BRIDGE_BINDINGS. */
    public function assets(string $name): Service { return new Service($this, 'service', $name); }
    public function browser(string $name): Service { return new Service($this, 'browser', $name); }
    public function dispatch(string $name): Dispatch { return new Dispatch($this, $name); }
    public function loader(string $name): Loader { return new Loader($this, $name); }
    public function durableObject(string $name): DurableObject { return new DurableObject($this, $name); }
    public function ai(string $name): Ai { return new Ai($this, $name); }
    public function analytics(string $name): Analytics { return new Analytics($this, $name); }
    public function rateLimit(string $name): RateLimit { return new RateLimit($this, $name); }
    public function secret(string $name): Secret { return new Secret($this, $name); }
    public function email(string $name): Email { return new Email($this, $name); }
    public function workflow(string $name): Workflow { return new Workflow($this, $name); }
    public function vectorize(string $name): Vectorize { return new Vectorize($this, $name); }

    /** @return list<array{name:string,kind:string}> the bindings this token can reach */
    public function bindings(): array
    {
        return $this->json('GET', '/v1')['bindings'];
    }

    /**
     * @internal One call. $body is a string or an open stream (uploaded as is); $sink an open stream the
     * answer is written to instead of memory. Returns [status, lower-case headers, body].
     * @param array<string,scalar|null> $query
     */
    public function raw(string $method, string $path, array $query = [], mixed $body = null, array $headers = [], mixed $sink = null): array
    {
        $qs = http_build_query(array_filter($query, fn ($v) => $v !== null), '', '&', PHP_QUERY_RFC3986);
        $h = $this->headers + $headers;
        if ($body !== null && ! isset(array_change_key_case($h, CASE_LOWER)['content-type'])) {
            $h['Content-Type'] = 'application/octet-stream';
        }
        if ($this->token !== null && $this->token !== '') {
            $h['Authorization'] = 'Bearer '.$this->token;
        }

        return ($this->transport)($method, $this->url.$path.($qs === '' ? '' : "?$qs"), $h, $body, $sink);
    }

    /** @internal Call a JSON endpoint and return the decoded `value`. */
    public function json(string $method, string $path, array $query = [], ?array $body = null, array $headers = []): mixed
    {
        $headers += $body === null ? [] : ['Content-Type' => 'application/json'];
        [$status, , $raw] = $this->raw($method, $path, $query, $body === null ? null : json_encode($body, JSON_THROW_ON_ERROR | JSON_UNESCAPED_SLASHES), $headers);

        return self::value($status, $raw);
    }

    /** @internal Decode a JSON answer; throws BindingsError for {ok:false} and for anything else that is not ok. */
    public static function value(int $status, string $raw): mixed
    {
        $r = json_decode($raw, true);
        if (! is_array($r) || ! array_key_exists('ok', $r)) {
            throw new BindingsError('bad_response', "HTTP $status, not a bridge answer", $status);
        }
        if (! $r['ok']) {
            throw new BindingsError($r['error']['code'] ?? 'error', $r['error']['message'] ?? 'error', $status);
        }

        return $r['value'] ?? null;
    }

    private function curl(string $method, string $url, array $headers, mixed $body, mixed $sink): array
    {
        $h = [];
        foreach ($headers as $k => $v) {
            $h[] = "$k: $v";
        }
        $out = [];
        $buf = '';
        $ch = curl_init($url);
        curl_setopt_array($ch, [
            CURLOPT_CUSTOMREQUEST => $method, CURLOPT_HTTPHEADER => $h, CURLOPT_TIMEOUT => $this->timeout,
            CURLOPT_HEADERFUNCTION => function ($c, $line) use (&$out) {
                if (str_contains($line, ':')) { [$k, $v] = explode(':', $line, 2); $out[strtolower(trim($k))] = trim($v); }
                return strlen($line);
            },
            CURLOPT_WRITEFUNCTION => function ($c, $data) use (&$buf, $sink) {
                // a sink only receives a successful answer: an error body stays in memory to be read
                if ($sink !== null && curl_getinfo($c, CURLINFO_RESPONSE_CODE) === 200) { fwrite($sink, $data); } else { $buf .= $data; }
                return strlen($data);
            },
        ]);
        if (is_resource($body)) {
            curl_setopt_array($ch, [CURLOPT_UPLOAD => true, CURLOPT_INFILE => $body, CURLOPT_INFILESIZE => fstat($body)['size']]);
        } elseif ($body !== null) {
            curl_setopt($ch, CURLOPT_POSTFIELDS, $body);
        }
        if (curl_exec($ch) === false) {
            throw new BindingsError('transport', curl_error($ch));
        }

        return [curl_getinfo($ch, CURLINFO_RESPONSE_CODE), $out, $buf];
    }
}
