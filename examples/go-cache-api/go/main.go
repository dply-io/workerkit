//go:build js && wasm

package main

// GET /slow?n=1 -> a "slow origin" response cached for 60 s in caches.default; GET /named -> the same through
// caches.open("mine"); DELETE /slow?n=1 -> cache.delete. Same API as cache-api.
import (
	"context"
	"strconv"
	"time"

	"github.com/dply-io/workerkit/sdk/go/worker"
)

var originCalls int // lives as long as the worker stays awake

func main() {
	worker.Serve(func(ctx context.Context, env *worker.Env, r *worker.Request) (*worker.Response, error) {
		u := r.Parse()
		cache := worker.DefaultCache()
		if u.Path == "/named" {
			var err error
			if cache, err = worker.OpenCache(ctx, "mine"); err != nil {
				return nil, err
			}
		}
		key := u.Scheme + "://" + u.Host + "/slow"
		if u.RawQuery != "" {
			key += "?" + u.RawQuery
		}
		if r.Method == "DELETE" {
			ok, err := cache.Delete(ctx, key)
			return worker.Text(200, strconv.FormatBool(ok)), err
		}
		hdr := func(src string) worker.Header {
			return worker.Header{"x-source": {src}, "x-origin-calls": {strconv.Itoa(originCalls)}}
		}
		if hit, ok, err := cache.Match(ctx, key); err != nil {
			return nil, err
		} else if ok {
			return &worker.Response{Body: hit.Body, Header: hdr("cache")}, nil
		}
		originCalls++
		body := []byte("computed n=" + r.Query("n") + " at " + time.Now().UTC().Format("2006-01-02T15:04:05.000Z") + "\n")
		cached := &worker.Response{Status: 200, Header: worker.Header{"cache-control": {"public, max-age=60"}}, Body: body}
		worker.WaitUntil(ctx, func() { cache.Put(ctx, key, cached) }) // after the response, like ctx.waitUntil(cache.put(...))
		return &worker.Response{Body: body, Header: hdr("origin")}, nil
	})
}
