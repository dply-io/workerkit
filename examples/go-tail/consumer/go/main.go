//go:build js && wasm

package main

// The consumer: its Tail handler records every invocation of go-tail-producer in KV; GET / lists them.
import (
	"context"
	"encoding/json"
	"strconv"

	"github.com/dply-io/workerkit/sdk/go/worker"
)

func main() {
	worker.Run(worker.Handlers{
		Tail: func(ctx context.Context, env *worker.Env, events []worker.TailEvent) error {
			for i, e := range events {
				logs := []string{}
				for _, l := range e.Logs {
					logs = append(logs, l.Level+": "+fmtArgs(l.Message))
				}
				b, _ := json.Marshal(map[string]any{"script": e.ScriptName, "outcome": e.Outcome, "url": e.Event.Request.URL, "status": e.Event.Response.Status, "logs": logs})
				if err := env.KV("EVENTS").Put(ctx, strconv.FormatInt(e.EventTimestamp, 10)+"-"+strconv.Itoa(i), string(b), nil); err != nil {
					return err
				}
			}
			return nil
		},
		Fetch: func(ctx context.Context, env *worker.Env, r *worker.Request) (*worker.Response, error) {
			l, err := env.KV("EVENTS").List(ctx, worker.ListOptions{})
			if err != nil {
				return nil, err
			}
			out := []json.RawMessage{}
			for _, k := range l.Keys {
				v, _, _ := env.KV("EVENTS").Get(ctx, k.Name)
				out = append(out, json.RawMessage(v))
			}
			return worker.JSON(200, out)
		},
	})
}

func fmtArgs(a []any) string {
	s := ""
	for i, v := range a {
		if i > 0 {
			s += " "
		}
		if str, ok := v.(string); ok {
			s += str
		} else {
			b, _ := json.Marshal(v)
			s += string(b)
		}
	}
	return s
}
