//go:build js && wasm

package main

// A Go worker calling the JS worker examples/services/back (svc-back): GET /fetch -> BACK.fetch, /add -> RPC add,
// /types -> RPC with a Date, bytes and undefined, /greet -> the named entrypoint with props, /boom -> an error
// thrown across the binding. Same API as the services front. (The RPC side stays JS: Go cannot define a
// WorkerEntrypoint class.)
import (
	"context"
	"syscall/js"
	"time"

	"github.com/dply-io/workerkit/sdk/go/worker"
)

func main() {
	worker.Serve(func(ctx context.Context, env *worker.Env, r *worker.Request) (*worker.Response, error) {
		back, greeter := env.Fetcher("BACK"), env.Binding("GREETER")
		switch r.Parse().Path {
		case "/fetch":
			res, err := back.Get(ctx, "http://back/some/path")
			if err != nil {
				return nil, err
			}
			return &worker.Response{Status: res.Status, Body: res.Body}, nil
		case "/add":
			var sum int
			err := back.CallJSON(ctx, &sum, "add", 2, 40)
			if err != nil {
				return nil, err
			}
			return worker.JSON(200, map[string]any{"sum": sum})
		case "/types":
			v, err := back.Call(ctx, "describe", time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC), []byte{1, 2, 3}, js.Undefined())
			if err != nil {
				return nil, err
			}
			var out map[string]any
			if err := worker.FromJS(v, &out); err != nil {
				return nil, err
			}
			var m any
			worker.FromJS(js.Global().Get("Array").Call("from", v.Get("map")), &m)
			out["map"] = m
			return worker.JSON(200, out)
		case "/greet":
			v, err := greeter.Call(ctx, "greet", "tom")
			if err != nil {
				return nil, err
			}
			return worker.Text(200, v.String()+"\n"), nil
		case "/boom":
			_, err := back.Call(ctx, "boom")
			if err != nil {
				return worker.Text(200, "caught: "+err.Error()+"\n"), nil
			}
		}
		return worker.Text(404, "not found\n"), nil
	})
}
