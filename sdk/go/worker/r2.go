//go:build js && wasm

package worker

import (
	"context"
	"syscall/js"
	"time"
)

// R2 is an R2 bucket binding. Bodies are buffered in memory.
type R2 struct{ Binding }

// R2 returns the bucket bound as name.
func (e *Env) R2(name string) R2 { return R2{e.Binding(name)} }

// Object is an R2 object's metadata, and its Body when it came from Get.
type Object struct {
	Key            string            `json:"key"`
	Version        string            `json:"version"`
	Size           int64             `json:"size"`
	ETag           string            `json:"etag"`
	HTTPEtag       string            `json:"httpEtag"`
	Uploaded       time.Time         `json:"uploaded"`
	HTTPMetadata   HTTPMetadata      `json:"httpMetadata"`
	CustomMetadata map[string]string `json:"customMetadata"`
	Body           []byte            `json:"-"`
}

// HTTPMetadata is an object's standard headers.
type HTTPMetadata struct {
	ContentType        string `json:"contentType,omitempty"`
	ContentLanguage    string `json:"contentLanguage,omitempty"`
	ContentDisposition string `json:"contentDisposition,omitempty"`
	ContentEncoding    string `json:"contentEncoding,omitempty"`
	CacheControl       string `json:"cacheControl,omitempty"`
}

// PutOptions of an R2 put; zero fields are left out.
type R2PutOptions struct {
	HTTPMetadata   HTTPMetadata      `json:"httpMetadata"`
	CustomMetadata map[string]string `json:"customMetadata,omitempty"`
}

func decodeObject(v js.Value) (*Object, error) {
	if v.IsNull() || v.IsUndefined() {
		return nil, nil
	}
	o := &Object{}
	return o, FromJS(v, o)
}

// Head returns an object's metadata, or nil if it does not exist.
func (r R2) Head(ctx context.Context, key string) (*Object, error) {
	v, err := r.Call(ctx, "head", key)
	if err != nil {
		return nil, err
	}
	return decodeObject(v)
}

// Get returns the object and its body, or nil if it does not exist. rangeHeader is an HTTP Range value
// ("bytes=0-63") or "".
func (r R2) Get(ctx context.Context, key, rangeHeader string) (*Object, error) {
	args := []any{key}
	if rangeHeader != "" {
		h := js.Global().Get("Headers").New(map[string]any{"range": rangeHeader})
		args = append(args, map[string]any{"range": h})
	}
	v, err := r.Call(ctx, "get", args...)
	if err != nil || v.IsNull() || v.IsUndefined() {
		return nil, err
	}
	o, err := decodeObject(v)
	if err != nil {
		return nil, err
	}
	ab, err := Await(ctx, v.Call("arrayBuffer"))
	o.Body = Bytes(ab)
	return o, err
}

// Put stores body under key; opts may be nil.
func (r R2) Put(ctx context.Context, key string, body []byte, opts *R2PutOptions) (*Object, error) {
	args := []any{key, body}
	if opts != nil {
		args = append(args, opts)
	}
	v, err := r.Call(ctx, "put", args...)
	if err != nil {
		return nil, err
	}
	return decodeObject(v)
}

// Delete removes one or more keys.
func (r R2) Delete(ctx context.Context, keys ...string) error {
	var arg any = keys
	if len(keys) == 1 {
		arg = keys[0]
	}
	if len(keys) > 1 {
		a := make([]any, len(keys))
		for i, k := range keys {
			a[i] = k
		}
		arg = a
	}
	_, err := r.Call(ctx, "delete", arg)
	return err
}

// R2ListOptions narrow a List; zero fields are left out.
type R2ListOptions struct {
	Prefix    string `json:"prefix,omitempty"`
	Delimiter string `json:"delimiter,omitempty"`
	Cursor    string `json:"cursor,omitempty"`
	Limit     int    `json:"limit,omitempty"`
}

// R2List is one page of a listing.
type R2List struct {
	Objects           []Object `json:"objects"`
	DelimitedPrefixes []string `json:"delimitedPrefixes"`
	Truncated         bool     `json:"truncated"`
	Cursor            string   `json:"cursor"`
}

// List returns a page of objects.
func (r R2) List(ctx context.Context, o R2ListOptions) (out R2List, err error) {
	err = r.CallJSON(ctx, &out, "list", o)
	return
}

// MultipartUpload is an upload in parts.
type MultipartUpload struct{ v js.Value }

// Part is an uploaded part, for Complete.
type Part struct{ v js.Value }

// CreateMultipartUpload starts an upload of key.
func (r R2) CreateMultipartUpload(ctx context.Context, key string) (MultipartUpload, error) {
	v, err := r.Call(ctx, "createMultipartUpload", key)
	return MultipartUpload{v}, err
}

// UploadPart uploads part number n (from 1; every part but the last at least 5 MiB).
func (u MultipartUpload) UploadPart(ctx context.Context, n int, body []byte) (Part, error) {
	v, err := Await(ctx, u.v.Call("uploadPart", n, ToUint8Array(body)))
	return Part{v}, err
}

// Complete assembles the parts into the object.
func (u MultipartUpload) Complete(ctx context.Context, parts ...Part) (*Object, error) {
	a := make([]any, len(parts))
	for i, p := range parts {
		a[i] = p.v
	}
	v, err := Await(ctx, u.v.Call("complete", ToJS(a)))
	if err != nil {
		return nil, err
	}
	return decodeObject(v)
}
