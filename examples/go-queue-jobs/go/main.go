//go:build js && wasm

package main

// POST /send {"n":1} or {"n":1,"fail":true} -> JOBS.Send; POST /batch -> SendBatch of three; GET /log -> what the
// consumer wrote. The same worker is the queue consumer (and the dead-letter one). Same API as queue-jobs.
import (
	"context"
	"encoding/json"
	"strconv"

	"github.com/dply-io/workerkit/sdk/go/worker"
)

type job struct {
	N    int
	Fail bool
}

func main() {
	worker.Run(worker.Handlers{
		Fetch: func(ctx context.Context, env *worker.Env, r *worker.Request) (*worker.Response, error) {
			switch r.Parse().Path {
			case "/send":
				var j json.RawMessage = r.Body
				return worker.Text(200, "queued\n"), env.Queue("JOBS").Send(ctx, j, 0)
			case "/batch":
				err := env.Queue("JOBS").SendBatch(ctx, worker.QueueMessage{Body: job{N: 10}}, worker.QueueMessage{Body: job{N: 11}}, worker.QueueMessage{Body: job{N: 12}, DelaySeconds: 2})
				return worker.Text(200, "queued 3\n"), err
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
		},
		Queue: func(ctx context.Context, env *worker.Env, b *worker.Batch) error {
			log := env.KV("LOG")
			for _, m := range b.Messages {
				var j job
				json.Unmarshal(m.Body, &j)
				n := strconv.Itoa(j.N)
				switch {
				case b.Queue == "go-dead":
					log.Put(ctx, "dead:"+n, `{"attempts":`+strconv.Itoa(m.Attempts)+`}`, nil)
					m.Ack()
				case j.Fail:
					log.Put(ctx, "failed-attempt:"+n+":"+strconv.Itoa(m.Attempts), "retrying", nil)
					m.Retry(0)
				default:
					log.Put(ctx, "done:"+n, `{"attempts":`+strconv.Itoa(m.Attempts)+`,"batchSize":`+strconv.Itoa(len(b.Messages))+`}`, nil)
					m.Ack()
				}
			}
			return nil
		},
	})
}
