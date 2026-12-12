//go:build js && wasm

package main

// The secret lives in an org-level store and is read at call time. It is never returned: the answer is its
// length and a SHA-256 fingerprint (first 8 hex chars). Same API as secrets-store.
import (
	"context"
	"crypto/sha256"
	"encoding/hex"

	"github.com/dply-io/workerkit/sdk/go/worker"
)

func main() {
	worker.Serve(func(ctx context.Context, env *worker.Env, r *worker.Request) (*worker.Response, error) {
		key, err := env.Secret("STRIPE_KEY").Get(ctx)
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256([]byte(key))
		return worker.JSON(200, map[string]any{"binding": "STRIPE_KEY", "length": len(key), "hash_prefix": hex.EncodeToString(sum[:])[:8]})
	})
}
