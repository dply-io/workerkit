//go:build js && wasm

package main

// Shows vars, a secret from .dev.vars (its length only, never the value) and version metadata. Same as env-secrets.
import (
	"context"
	"strings"

	"github.com/dply-io/workerkit/sdk/go/worker"
)

func main() {
	worker.Serve(func(ctx context.Context, env *worker.Env, r *worker.Request) (*worker.Response, error) {
		var version map[string]any
		if err := worker.FromJS(env.Value("VERSION"), &version); err != nil {
			return nil, err
		}
		return worker.JSON(200, map[string]any{
			"greeting":     env.Var("GREETING"),
			"features":     strings.Split(env.Var("FEATURES"), ","),
			"apiKeyLength": len(env.Var("API_KEY")),
			"version":      version,
		})
	})
}
