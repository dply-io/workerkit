//go:build js && wasm

package main

// GET /start -> ORDER.Create; /status?id= -> Status; /approve?id= (&no) -> SendEvent; /log -> what the steps counted.
// The workflow class is JS (glue/workflow.js, the same OrderFlow as workflow-demo): Go cannot define a
// WorkflowEntrypoint. Same API as workflow-demo.
import (
	"context"
	"strconv"
	"time"

	"github.com/dply-io/workerkit/sdk/go/worker"
)

func main() {
	worker.Serve(func(ctx context.Context, env *worker.Env, r *worker.Request) (*worker.Response, error) {
		wf := env.Workflow("ORDER")
		switch r.Parse().Path {
		case "/start":
			inst, err := wf.Create(ctx, "demo-"+strconv.FormatInt(time.Now().UnixMilli(), 10), map[string]any{"items": []any{map[string]any{"price": 5, "qty": 2}, map[string]any{"price": 3, "qty": 1}}})
			if err != nil {
				return nil, err
			}
			return worker.JSON(200, map[string]any{"id": inst.ID})
		case "/status":
			inst, err := wf.Get(ctx, r.Query("id"))
			if err != nil {
				return nil, err
			}
			st, err := inst.Status(ctx)
			if err != nil {
				return nil, err
			}
			return worker.JSON(200, st)
		case "/approve":
			inst, err := wf.Get(ctx, r.Query("id"))
			if err != nil {
				return nil, err
			}
			_, no := r.Parse().Query()["no"]
			err = inst.SendEvent(ctx, "approval", map[string]any{"approved": !no, "by": "tom"})
			return worker.Text(200, "sent\n"), err
		case "/log":
			l, err := env.KV("LOG").List(ctx, worker.ListOptions{})
			if err != nil {
				return nil, err
			}
			out := map[string]string{}
			for _, k := range l.Keys {
				out[k.Name], _, _ = env.KV("LOG").Get(ctx, k.Name)
			}
			return worker.JSON(200, out)
		}
		return worker.Text(404, "not found\n"), nil
	})
}
