//go:build js && wasm

package worker

import (
	"context"
	"syscall/js"
)

// D1 is a D1 database binding.
type D1 struct{ Binding }

// D1 returns the database bound as name.
func (e *Env) D1(name string) D1 { return D1{e.Binding(name)} }

// Meta is what D1 reports about a query.
type Meta struct {
	LastRowID int64 `json:"last_row_id"`
	Changes   int64 `json:"changes"`
	Duration  float64
	RowsRead  int64 `json:"rows_read"`
	RowsWrite int64 `json:"rows_written"`
}

// Result is a query's rows (each a column -> value map) and meta.
type Result struct {
	Results []map[string]any `json:"results"`
	Success bool             `json:"success"`
	Meta    Meta             `json:"meta"`
}

// Stmt is a prepared statement.
type Stmt struct {
	v   js.Value
	db  D1
	err error
}

// Prepare makes a statement; ? and ?N are parameters.
func (d D1) Prepare(sql string) Stmt {
	v, err := d.Call(context.Background(), "prepare", sql) // synchronous in JS
	return Stmt{v, d, err}
}

// Bind returns the statement with its parameters set (nil, bool, numbers, strings, []byte).
func (s Stmt) Bind(args ...any) Stmt {
	if s.err != nil {
		return s
	}
	v, err := Binding{s.v, "d1 statement"}.Call(context.Background(), "bind", args...)
	return Stmt{v, s.db, err}
}

func (s Stmt) call(ctx context.Context, method string, args ...any) (js.Value, error) {
	if s.err != nil {
		return js.Undefined(), s.err
	}
	return Binding{s.v, "d1 statement"}.Call(ctx, method, args...)
}

// All runs the statement and returns every row.
func (s Stmt) All(ctx context.Context) (r Result, err error) {
	v, err := s.call(ctx, "all")
	if err != nil {
		return r, err
	}
	return r, FromJS(v, &r)
}

// Run runs the statement for its meta (last_row_id, changes).
func (s Stmt) Run(ctx context.Context) (r Result, err error) { return s.All(ctx) }

// First returns the first row decoded into out (a struct or map); ok is false when there is none.
func (s Stmt) First(ctx context.Context, out any) (ok bool, err error) {
	v, err := s.call(ctx, "first")
	if err != nil || v.IsNull() || v.IsUndefined() {
		return false, err
	}
	return true, FromJS(v, out)
}

// Exec runs SQL (several statements separated by newlines) without parameters.
func (d D1) Exec(ctx context.Context, sql string) error {
	_, err := d.Call(ctx, "exec", sql)
	return err
}

// Batch runs the statements in one transaction: all or nothing.
func (d D1) Batch(ctx context.Context, stmts ...Stmt) ([]Result, error) {
	a := make([]any, len(stmts))
	for i, s := range stmts {
		if s.err != nil {
			return nil, s.err
		}
		a[i] = s.v
	}
	var out []Result
	return out, d.CallJSON(ctx, &out, "batch", a)
}
