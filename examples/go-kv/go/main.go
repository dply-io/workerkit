//go:build js && wasm

// Counts hits in KV, from Go. Built with GOOS=js GOARCH=wasm by ../build.sh.
package main

import (
	"context"
	"strconv"
	"time"

	"github.com/dply-io/workerkit/sdk/go/worker"
)

func main() {
	worker.Serve(func(ctx context.Context, env *worker.Env, r *worker.Request) (*worker.Response, error) {
		kv := env.KV("KV")
		path := r.Parse().Path
		switch {
		case path == "/slow": // timers work inside a request, and requests overlap
			ms, _ := strconv.Atoi(r.Query("ms"))
			if ms == 0 {
				ms = 200
			}
			tctx, cancel := context.WithTimeout(ctx, time.Duration(ms+500)*time.Millisecond) // context timeouts too
			defer cancel()
			select {
			case <-time.After(time.Duration(ms) * time.Millisecond):
				return worker.Text(200, "slept\n"), nil
			case <-tctx.Done():
				return nil, tctx.Err()
			}
		case r.Method == "DELETE":
			return worker.Text(200, "reset\n"), kv.Delete(ctx, "n")
		case path == "/keys":
			l, err := kv.List(ctx, worker.ListOptions{})
			if err != nil {
				return nil, err
			}
			return worker.JSON(200, l)
		}
		v, _, err := kv.Get(ctx, "n")
		if err != nil {
			return nil, err
		}
		n, _ := strconv.Atoi(v)
		n++
		if err := kv.Put(ctx, "n", strconv.Itoa(n), nil); err != nil {
			return nil, err
		}
		return worker.Text(200, env.Var("GREETING")+" "+strconv.Itoa(n)+" (from Go)\n"), nil
	})
}
