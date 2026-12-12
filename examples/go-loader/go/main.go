//go:build js && wasm

package main

// GET /run?x=21 runs code that arrives at runtime in its own isolate (no network): the Worker Loader binding.
// Same as the /run route of loader-and-stubs.
import (
	"context"

	"github.com/dply-io/workerkit/sdk/go/worker"
)

func main() {
	worker.Serve(func(ctx context.Context, env *worker.Env, r *worker.Request) (*worker.Response, error) {
		if r.Parse().Path != "/run" {
			return worker.Text(404, "not found\n"), nil
		}
		w, err := env.Loader("LOADER").Get(ctx, "doubler-v1", worker.WorkerCode{
			CompatibilityDate: "2025-01-01",
			MainModule:        "main.js",
			Modules:           map[string]string{"main.js": "export default { fetch(req) { return new Response(String(Number(new URL(req.url).searchParams.get('x')) * 2)); } }"},
			NoNetwork:         true,
		})
		if err != nil {
			return nil, err
		}
		return w.Fetch(ctx, r)
	})
}
