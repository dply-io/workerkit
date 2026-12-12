//go:build js && wasm

package main

// GET /<name> bumps the Child facet inside the Parent object of that name and returns {facetCount}.
// Go addresses the Parent with IDFromName and calls it; the Parent class and its facet are JS (glue/facets.js).
import (
	"context"
	"strings"

	"github.com/dply-io/workerkit/sdk/go/worker"
)

func main() {
	worker.Serve(func(ctx context.Context, env *worker.Env, r *worker.Request) (*worker.Response, error) {
		name := strings.Trim(r.Parse().Path, "/")
		if name == "" {
			name = "p"
		}
		ns := env.DurableObjects("PARENT")
		id, err := ns.IDFromName(ctx, name)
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
