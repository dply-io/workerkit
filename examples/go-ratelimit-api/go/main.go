//go:build js && wasm

package main

// GET /?key=k answers ok for the first 3 requests per key a minute, then 429. Same API as ratelimit-api.
import (
	"context"

	"github.com/dply-io/workerkit/sdk/go/worker"
)

func main() {
	worker.Serve(func(ctx context.Context, env *worker.Env, r *worker.Request) (*worker.Response, error) {
		key := r.Query("key")
		if key == "" {
			if key = r.Header.Get("cf-connecting-ip"); key == "" {
				key = "anonymous"
			}
		}
		ok, err := env.RateLimit("LIMITER").Limit(ctx, key)
		if err != nil {
			return nil, err
		}
		if !ok {
			return worker.Text(429, "rate limited: "+key+"\n"), nil
		}
		return worker.Text(200, "ok for "+key+"\n"), nil
	})
}
