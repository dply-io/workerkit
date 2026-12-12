//go:build js && wasm

package main

// GET /chat?q=... -> AI.Run text generation; /stream?q=... -> the event stream (buffered); /embed?q=a,b -> embeddings.
// Same API as ai-chat.
import (
	"context"
	"strings"

	"github.com/dply-io/workerkit/sdk/go/worker"
)

func main() {
	worker.Serve(func(ctx context.Context, env *worker.Env, r *worker.Request) (*worker.Response, error) {
		ai := env.AI("AI")
		q := r.Query("q")
		if q == "" {
			q = "hello"
		}
		var out any
		switch r.Parse().Path {
		case "/chat":
			err := ai.Run(ctx, "@cf/meta/llama-3.1-8b-instruct", map[string]any{"messages": []any{
				map[string]any{"role": "system", "content": "be brief"}, map[string]any{"role": "user", "content": q}}, "max_tokens": 64}, &out)
			if err != nil {
				return nil, err
			}
			return worker.JSON(200, out)
		case "/stream":
			s, err := ai.RunText(ctx, "@cf/meta/llama-3.1-8b-instruct", map[string]any{"prompt": q, "stream": true})
			if err != nil {
				return nil, err
			}
			return &worker.Response{Header: worker.Header{"content-type": {"text/event-stream"}}, Body: []byte(s)}, nil
		case "/embed":
			err := ai.Run(ctx, "@cf/baai/bge-base-en-v1.5", map[string]any{"text": strings.Split(q, ",")}, &out)
			if err != nil {
				return nil, err
			}
			return worker.JSON(200, out)
		}
		return worker.Text(404, "not found\n"), nil
	})
}
