//go:build js && wasm

package main

// A platform worker that runs each customer's own worker by name: GET /<customer>/... Same as dispatch/platform;
// the customers are the JS workers in examples/dispatch (customers--acme, customers--bob).
import (
	"context"
	"strings"

	"github.com/dply-io/workerkit/sdk/go/worker"
)

func main() {
	worker.Serve(func(ctx context.Context, env *worker.Env, r *worker.Request) (*worker.Response, error) {
		parts := strings.SplitN(strings.TrimPrefix(r.Parse().Path, "/"), "/", 2)
		if parts[0] == "" {
			return worker.Text(404, "use /<customer>/...\n"), nil
		}
		rest := ""
		if len(parts) == 2 {
			rest = parts[1]
		}
		w, err := env.Dispatch("DISPATCHER").Get(ctx, parts[0])
		if err == nil {
			var res *worker.Response
			c := *r
			c.URL = "http://customer/" + rest
			if res, err = w.Fetch(ctx, &c); err == nil {
				return res, nil
			}
		}
		return worker.Text(404, err.Error()+"\n"), nil
	})
}
