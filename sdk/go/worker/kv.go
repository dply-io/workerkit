//go:build js && wasm

package worker

import "context"

// KV is a Workers KV namespace binding.
type KV struct{ Binding }

// KV returns the KV namespace bound as name.
func (e *Env) KV(name string) KV { return KV{e.Binding(name)} }

// Get returns the value at key; ok is false when the key does not exist.
func (k KV) Get(ctx context.Context, key string) (val string, ok bool, err error) {
	v, err := k.Call(ctx, "get", key)
	if err != nil || v.IsNull() || v.IsUndefined() {
		return "", false, err
	}
	return v.String(), true, nil
}

// GetBytes is Get for binary values.
func (k KV) GetBytes(ctx context.Context, key string) (val []byte, ok bool, err error) {
	v, err := k.Call(ctx, "get", key, "arrayBuffer")
	if err != nil || v.IsNull() || v.IsUndefined() {
		return nil, false, err
	}
	return Bytes(v), true, nil
}

// PutOptions are KV's put options; zero fields are left out.
type PutOptions struct {
	ExpirationTTL int            // seconds from now
	Expiration    int64          // unix seconds
	Metadata      map[string]any // at most 1 KiB of JSON
}

func (o *PutOptions) js() any {
	m := map[string]any{}
	if o != nil {
		if o.ExpirationTTL > 0 {
			m["expirationTtl"] = o.ExpirationTTL
		}
		if o.Expiration > 0 {
			m["expiration"] = o.Expiration
		}
		if o.Metadata != nil {
			m["metadata"] = o.Metadata
		}
	}
	return m
}

// Put stores a string value; opts may be nil.
func (k KV) Put(ctx context.Context, key, val string, opts *PutOptions) error {
	_, err := k.Call(ctx, "put", key, val, opts.js())
	return err
}

// PutBytes stores a binary value; opts may be nil.
func (k KV) PutBytes(ctx context.Context, key string, val []byte, opts *PutOptions) error {
	_, err := k.Call(ctx, "put", key, ToUint8Array(val), opts.js())
	return err
}

// Delete removes key (no error if it is absent).
func (k KV) Delete(ctx context.Context, key string) error {
	_, err := k.Call(ctx, "delete", key)
	return err
}

// ListOptions narrow a List; zero fields are left out.
type ListOptions struct {
	Prefix string
	Limit  int
	Cursor string
}

// ListKey is one entry of a listing.
type ListKey struct {
	Name       string         `json:"name"`
	Expiration int64          `json:"expiration"`
	Metadata   map[string]any `json:"metadata"`
}

// ListResult is one page of keys; pass Cursor back while ListComplete is false.
type ListResult struct {
	Keys         []ListKey `json:"keys"`
	ListComplete bool      `json:"list_complete"`
	Cursor       string    `json:"cursor"`
}

// List returns a page of keys.
func (k KV) List(ctx context.Context, o ListOptions) (ListResult, error) {
	m := map[string]any{}
	if o.Prefix != "" {
		m["prefix"] = o.Prefix
	}
	if o.Limit > 0 {
		m["limit"] = o.Limit
	}
	if o.Cursor != "" {
		m["cursor"] = o.Cursor
	}
	var out ListResult
	err := k.CallJSON(ctx, &out, "list", m)
	return out, err
}
