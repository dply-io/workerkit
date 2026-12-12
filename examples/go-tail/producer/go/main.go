//go:build js && wasm

package main

// The producer: every invocation is reported to go-tail-consumer. GET /events -> what the consumer recorded.
import (
	"context"
	"fmt"

	"github.com/dply-io/workerkit/sdk/go/worker"
)

func main() {
	worker.Serve(func(ctx context.Context, env *worker.Env, r *worker.Request) (*worker.Response, error) {
		path := r.Parse().Path
		if path == "/events" {
			res, err := env.Fetcher("CONSUMER").Get(ctx, "http://consumer/")
			if err != nil {
				return nil, err
			}
			return &worker.Response{Header: worker.Header{"content-type": {"application/json"}}, Body: res.Body}, nil
		}
		fmt.Println("handling", path) // Go's stdout is the Worker's console.log, so the tail sees it
		if path == "/boom" {
			return nil, fmt.Errorf("something broke")
		}
		return worker.Text(200, "ok\n"), nil
	})
}
