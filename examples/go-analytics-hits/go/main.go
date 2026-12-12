//go:build js && wasm

package main

// GET /page/<name> records a data point and answers at once: WriteDataPoint does not wait. Same API as analytics-hits.
import (
	"context"
	"strings"
	"time"

	"github.com/dply-io/workerkit/sdk/go/worker"
)

func main() {
	worker.Serve(func(ctx context.Context, env *worker.Env, r *worker.Request) (*worker.Response, error) {
		started := time.Now()
		page := "home"
		if p := strings.Split(r.Parse().Path, "/"); len(p) > 2 && p[2] != "" {
			page = p[2]
		}
		ua, from := r.Header.Get("user-agent"), r.Query("from")
		if ua == "" {
			ua = "unknown"
		}
		if from == "" {
			from = "direct"
		}
		err := env.Analytics("HITS").WriteDataPoint(worker.DataPoint{Indexes: []string{page}, Blobs: []string{ua, from}, Doubles: []float64{1, float64(time.Since(started).Milliseconds())}})
		return worker.Text(200, "counted "+page+"\n"), err
	})
}
