//go:build js && wasm

package main

// GET /api/hello -> JSON from the worker; /from-assets -> the worker fetches /about from its own assets (the static
// files are examples/assets-site/public). Same API as assets-site.
import (
	"context"
	"regexp"
	"strconv"

	"github.com/dply-io/workerkit/sdk/go/worker"
)

var title = regexp.MustCompile(`<title>(.*?)</title>`)

func main() {
	worker.Serve(func(ctx context.Context, env *worker.Env, r *worker.Request) (*worker.Response, error) {
		switch r.Parse().Path {
		case "/api/hello":
			return worker.JSON(200, map[string]string{"hello": "from the worker"})
		case "/from-assets":
			res, err := env.Fetcher("ASSETS").Get(ctx, "http://assets/about")
			if err != nil {
				return nil, err
			}
			t := ""
			if m := title.FindSubmatch(res.Body); m != nil {
				t = string(m[1])
			}
			return worker.Text(200, "the worker fetched /about from its assets: "+strconv.Itoa(res.Status)+", "+strconv.Itoa(len(res.Body))+" bytes, title \""+t+"\"\n"), nil
		}
		return worker.Text(404, "worker: not found\n"), nil
	})
}
