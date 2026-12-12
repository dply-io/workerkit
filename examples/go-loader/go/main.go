//go:build js && wasm

package main

// GET /run?x=21 runs code that arrives at runtime in its own isolate (no network): the Worker Loader binding.
// Same as the /run route of loader-and-stubs. GET /hello and GET /net are the loader-sandbox demo: two fixed scripts,
// the second tries fetch() and is blocked.
import (
	"context"

	"github.com/dply-io/workerkit/sdk/go/worker"
)

// scripts maps a path to the loaded worker's id and source. All fixed: nothing a visitor sends is run.
var scripts = map[string][2]string{
	"/run":   {"doubler-v1", "export default { fetch(req) { return new Response(String(Number(new URL(req.url).searchParams.get('x')) * 2)); } }"},
	"/hello": {"hello-v1", "export default { fetch() { return new Response('hello from a sandbox'); } }"},
	"/net":   {"net-v1", "export default { async fetch() { try { await fetch('https://example.com/'); return new Response('reached the internet'); } catch (e) { return new Response('blocked: ' + e.message); } } }"},
}

func main() {
	worker.Serve(func(ctx context.Context, env *worker.Env, r *worker.Request) (*worker.Response, error) {
		sc, ok := scripts[r.Parse().Path]
		if !ok {
			return worker.Text(404, "not found\n"), nil
		}
		w, err := env.Loader("LOADER").Get(ctx, sc[0], worker.WorkerCode{
			CompatibilityDate: "2025-01-01",
			MainModule:        "main.js",
			Modules:           map[string]string{"main.js": sc[1]},
			NoNetwork:         true,
		})
		if err != nil {
			return nil, err
		}
		return w.Fetch(ctx, r)
	})
}
