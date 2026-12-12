//go:build js && wasm

package worker

import (
	"context"
	"syscall/js"
)

// Cache is the Cache API: caches.default or a named cache.
type Cache struct{ Binding }

// DefaultCache is caches.default.
func DefaultCache() Cache {
	return Cache{Binding{js.Global().Get("caches").Get("default"), "caches.default"}}
}

// OpenCache is caches.open(name).
func OpenCache(ctx context.Context, name string) (Cache, error) {
	v, err := Binding{js.Global().Get("caches"), "caches"}.Call(ctx, "open", name)
	return Cache{Binding{v, "cache " + name}}, err
}

// Match returns the cached response for a GET of url; ok is false on a miss.
func (c Cache) Match(ctx context.Context, url string) (res *Response, ok bool, err error) {
	v, err := c.Call(ctx, "match", url)
	if err != nil || v.IsUndefined() || v.IsNull() {
		return nil, false, err
	}
	res, err = decodeJSResponse(ctx, v)
	return res, err == nil, err
}

// Put caches res for a GET of url. res needs a cache-control header (for example "public, max-age=60").
func (c Cache) Put(ctx context.Context, url string, res *Response) error {
	init := map[string]any{"status": res.Status, "headers": headerPairs(res.Header)}
	r := js.Global().Get("Response").New(ToUint8Array(res.Body), ToJS(init))
	_, err := c.Call(ctx, "put", url, r)
	return err
}

// Delete evicts url; it reports whether something was cached.
func (c Cache) Delete(ctx context.Context, url string) (bool, error) {
	v, err := c.Call(ctx, "delete", url)
	return v.Truthy(), err
}
