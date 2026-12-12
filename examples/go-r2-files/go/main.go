//go:build js && wasm

package main

// PUT /f/<key> (body), GET /f/<key> (Range works), HEAD /f/<key>, DELETE /f/<key>,
// GET /list?prefix=&delimiter=&cursor=, POST /multipart/<key> (a 5 MiB part + a tail). Same API as r2-files.
import (
	"bytes"
	"context"
	"strconv"
	"strings"

	"github.com/dply-io/workerkit/sdk/go/worker"
)

func main() {
	worker.Serve(func(ctx context.Context, env *worker.Env, r *worker.Request) (*worker.Response, error) {
		files := env.R2("FILES")
		path := r.Parse().Path
		key := strings.TrimPrefix(strings.TrimPrefix(path, "/f/"), "/multipart/")
		switch {
		case strings.HasPrefix(path, "/f/") && r.Method == "PUT":
			ct := r.Header.Get("content-type")
			if ct == "" {
				ct = "application/octet-stream"
			}
			o, err := files.Put(ctx, key, r.Body, &worker.R2PutOptions{HTTPMetadata: worker.HTTPMetadata{ContentType: ct}, CustomMetadata: map[string]string{"by": "go-r2-files"}})
			if err != nil {
				return nil, err
			}
			return worker.JSON(200, map[string]any{"key": o.Key, "size": o.Size, "etag": o.ETag})
		case strings.HasPrefix(path, "/f/") && r.Method == "HEAD":
			o, err := files.Head(ctx, key)
			if err != nil || o == nil {
				return &worker.Response{Status: 404}, err
			}
			return &worker.Response{Header: worker.Header{"content-length": {strconv.FormatInt(o.Size, 10)}, "etag": {o.HTTPEtag}}}, nil
		case strings.HasPrefix(path, "/f/") && r.Method == "GET":
			rng := r.Header.Get("range")
			o, err := files.Get(ctx, key, rng)
			if err != nil {
				return nil, err
			}
			if o == nil {
				return worker.Text(404, "not found\n"), nil
			}
			status := 200
			if rng != "" {
				status = 206
			}
			return &worker.Response{Status: status, Body: o.Body, Header: worker.Header{"content-type": {o.HTTPMetadata.ContentType}, "etag": {o.HTTPEtag}}}, nil
		case strings.HasPrefix(path, "/f/") && r.Method == "DELETE":
			return worker.Text(200, "deleted\n"), files.Delete(ctx, key)
		case path == "/list":
			limit := 2
			l, err := files.List(ctx, worker.R2ListOptions{Prefix: r.Query("prefix"), Delimiter: r.Query("delimiter"), Cursor: r.Query("cursor"), Limit: limit})
			if err != nil {
				return nil, err
			}
			keys := []string{}
			for _, o := range l.Objects {
				keys = append(keys, o.Key)
			}
			return worker.JSON(200, map[string]any{"keys": keys, "prefixes": l.DelimitedPrefixes, "truncated": l.Truncated, "cursor": l.Cursor})
		case strings.HasPrefix(path, "/multipart/") && r.Method == "POST":
			up, err := files.CreateMultipartUpload(ctx, key)
			if err != nil {
				return nil, err
			}
			p1, err := up.UploadPart(ctx, 1, bytes.Repeat([]byte("a"), 5<<20))
			if err != nil {
				return nil, err
			}
			p2, err := up.UploadPart(ctx, 2, []byte("tail"))
			if err != nil {
				return nil, err
			}
			o, err := up.Complete(ctx, p1, p2)
			if err != nil {
				return nil, err
			}
			return worker.JSON(200, map[string]any{"size": o.Size, "etag": o.ETag})
		}
		return worker.Text(404, "not found\n"), nil
	})
}
