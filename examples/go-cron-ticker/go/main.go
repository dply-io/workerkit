//go:build js && wasm

package main

// A Cron Trigger every minute and every two: each run writes a key; GET / lists them. Same as cron-ticker.
import (
	"context"

	"github.com/dply-io/workerkit/sdk/go/worker"
)

func main() {
	worker.Run(worker.Handlers{
		Scheduled: func(ctx context.Context, env *worker.Env, e worker.ScheduledEvent) error {
			return env.KV("TICKS").Put(ctx, e.Cron+"@"+e.ScheduledTime.UTC().Format("2006-01-02T15:04:05.000Z"), "ran", nil)
		},
		Fetch: func(ctx context.Context, env *worker.Env, r *worker.Request) (*worker.Response, error) {
			l, err := env.KV("TICKS").List(ctx, worker.ListOptions{})
			if err != nil {
				return nil, err
			}
			names := []string{}
			for _, k := range l.Keys {
				names = append(names, k.Name)
			}
			return worker.JSON(200, names)
		},
	})
}
