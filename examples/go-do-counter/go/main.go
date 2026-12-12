//go:build js && wasm

package main

// One Counter object per name, with SQLite storage: GET /hit/<name>, /alarm/<name>?in=2, /state/<name>.
// The Go worker addresses the objects; the Counter class is JS (glue/counter.js, the same class as do-counter):
// Go cannot define a Durable Object class. Same API as do-counter.
import (
	"context"
	"strings"

	"github.com/dply-io/workerkit/sdk/go/worker"
)

func main() {
	worker.Serve(func(ctx context.Context, env *worker.Env, r *worker.Request) (*worker.Response, error) {
		parts := strings.Split(r.Parse().Path, "/") // "", op, name
		if len(parts) < 3 || parts[2] == "" {
			return worker.Text(404, "use /hit|alarm|state/<name>\n"), nil
		}
		ns := env.DurableObjects("COUNTER")
		id, err := ns.IDFromName(ctx, parts[2])
		if err != nil {
			return nil, err
		}
		stub, err := ns.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		return stub.Fetch(ctx, r)
	})
}
