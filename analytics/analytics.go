// Package analytics implements Workers Analytics Engine: writeDataPoint stores each data
// point (unlike a local simulator that drops them) in the tenant's own libSQL database, and a
// SQL query API reads them back. Each dataset is a table with the Cloudflare column names:
// timestamp, index1, blob1..blob20, double1..double20, _sample_interval.
package analytics

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/dply-io/workerkit/d1"
	"github.com/dply-io/workerkit/meter"
)

var nameRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)

// Store keeps data points in sqld, one namespace per tenant.
type Store struct {
	Hrana *d1.Hrana
	Now   func() time.Time

	mu      sync.Mutex
	created map[string]bool
}

// Point is one writeDataPoint call.
type Point struct {
	Indexes []string  `json:"indexes"`
	Blobs   []*string `json:"blobs"`
	Doubles []float64 `json:"doubles"`
}

func ns(tenant string) string { return d1.Namespace(tenant, "analytics-engine") }

func (s *Store) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func ddl(dataset string) string {
	cols := []string{"timestamp INTEGER NOT NULL", "index1 TEXT"}
	for i := 1; i <= 20; i++ {
		cols = append(cols, fmt.Sprintf("blob%d TEXT", i))
	}
	for i := 1; i <= 20; i++ {
		cols = append(cols, fmt.Sprintf("double%d REAL", i))
	}
	cols = append(cols, "_sample_interval INTEGER NOT NULL DEFAULT 1")
	return "CREATE TABLE IF NOT EXISTS \"" + dataset + "\" (" + strings.Join(cols, ", ") + ")"
}

// Write stores points in the dataset (created on first use). Limits follow Cloudflare's:
// one index of at most 96 bytes, 20 blobs, 20 doubles, 16 KB of blobs and index together.
func (s *Store) Write(tenant, dataset string, points []Point) error {
	if !nameRe.MatchString(dataset) {
		return errors.New("bad dataset name")
	}
	ts := s.now().UnixMilli()
	stmts := []d1.Stmt{}
	s.mu.Lock()
	first := !s.created[tenant+"/"+dataset]
	s.mu.Unlock()
	if first {
		stmts = append(stmts, d1.Stmt{SQL: ddl(dataset)})
	}
	cols := []string{"timestamp", "index1"}
	for i := 1; i <= 20; i++ {
		cols = append(cols, fmt.Sprintf("blob%d", i))
	}
	for i := 1; i <= 20; i++ {
		cols = append(cols, fmt.Sprintf("double%d", i))
	}
	q := "INSERT INTO \"" + dataset + "\" (" + strings.Join(cols, ", ") + ") VALUES (?" + strings.Repeat(", ?", len(cols)-1) + ")"
	for _, p := range points {
		if len(p.Indexes) > 1 || len(p.Blobs) > 20 || len(p.Doubles) > 20 {
			return errors.New("a data point has at most 1 index, 20 blobs and 20 doubles")
		}
		size := 0
		args := make([]any, 0, len(cols))
		args = append(args, float64(ts))
		if len(p.Indexes) == 1 {
			if len(p.Indexes[0]) > 96 {
				return errors.New("an index is limited to 96 bytes")
			}
			size += len(p.Indexes[0])
			args = append(args, p.Indexes[0])
		} else {
			args = append(args, nil)
		}
		for i := 0; i < 20; i++ {
			if i < len(p.Blobs) && p.Blobs[i] != nil {
				size += len(*p.Blobs[i])
				args = append(args, *p.Blobs[i])
			} else {
				args = append(args, nil)
			}
		}
		for i := 0; i < 20; i++ {
			if i < len(p.Doubles) {
				args = append(args, p.Doubles[i])
			} else {
				args = append(args, nil)
			}
		}
		if size > 16<<10 {
			return errors.New("a data point's index and blobs are limited to 16 KB together")
		}
		stmts = append(stmts, d1.Stmt{SQL: q, Args: args})
	}
	if _, err := s.Hrana.Query(ns(tenant), stmts...); err != nil {
		return err
	}
	if first {
		s.mu.Lock()
		if s.created == nil {
			s.created = map[string]bool{}
		}
		s.created[tenant+"/"+dataset] = true
		s.mu.Unlock()
	}
	return nil
}

// Create makes the dataset's table ahead of the first write.
func (s *Store) Create(tenant, dataset string) error {
	if !nameRe.MatchString(dataset) {
		return errors.New("bad dataset name")
	}
	if _, err := s.Hrana.Query(ns(tenant), d1.Stmt{SQL: ddl(dataset)}); err != nil {
		return err
	}
	s.mu.Lock()
	if s.created == nil {
		s.created = map[string]bool{}
	}
	s.created[tenant+"/"+dataset] = true
	s.mu.Unlock()
	return nil
}

// Drop deletes the dataset and its points; the next write makes the table again.
func (s *Store) Drop(tenant, dataset string) error {
	if !nameRe.MatchString(dataset) {
		return errors.New("bad dataset name")
	}
	if _, err := s.Hrana.Query(ns(tenant), d1.Stmt{SQL: "DROP TABLE IF EXISTS \"" + dataset + "\""}); err != nil {
		return err
	}
	s.mu.Lock()
	delete(s.created, tenant+"/"+dataset)
	s.mu.Unlock()
	return nil
}

var forbidden = regexp.MustCompile(`(?i)\b(attach|detach|pragma|load_extension|insert|update|delete|drop|create|alter|replace|vacuum|reindex)\b`)

// Query runs one read-only SELECT (or WITH ... SELECT) against the tenant's datasets and
// returns at most limit rows (10,000) in Cloudflare's JSON shape.
func (s *Store) Query(tenant, sql string, limit int) (map[string]any, error) {
	sql = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(sql), ";"))
	low := strings.ToLower(sql)
	if !(strings.HasPrefix(low, "select") || strings.HasPrefix(low, "with")) || strings.Contains(sql, ";") || forbidden.MatchString(sql) {
		return nil, errors.New("only a single SELECT statement is allowed")
	}
	if limit <= 0 || limit > 10000 {
		limit = 10000
	}
	res, err := s.Hrana.Query(ns(tenant), d1.Stmt{SQL: fmt.Sprintf("SELECT * FROM (%s) LIMIT %d", sql, limit)})
	if err != nil {
		return nil, err
	}
	r := res[0]
	data := make([]map[string]any, len(r.Rows))
	for i, row := range r.Rows {
		data[i] = map[string]any{}
		for j, v := range row {
			data[i][r.Columns[j]] = v
		}
	}
	meta := make([]map[string]string, len(r.Columns))
	for i, c := range r.Columns {
		meta[i] = map[string]string{"name": c}
	}
	return map[string]any{"meta": meta, "data": data, "rows": len(data)}, nil
}

// Handler is the gateway service behind a dataset binding: POST /write with one data point
// or an array. X-Dataset is injected by workerd from the binding's config.
type Handler struct {
	Store   *Store
	Resolve func(token string) (tenant string, ok bool)
}

func (h Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	tenant, ok := h.Resolve(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	dataset := r.Header.Get("X-Dataset")
	if !ok || dataset == "" || r.Method != "POST" || r.URL.Path != "/write" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	b, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	var points []Point
	if len(b) > 0 && b[0] == '[' {
		json.Unmarshal(b, &points)
	} else {
		var p Point
		json.Unmarshal(b, &p)
		points = []Point{p}
	}
	if len(points) == 0 || len(points) > 250 {
		http.Error(w, "send 1 to 250 data points", http.StatusBadRequest)
		return
	}
	if err := h.Store.Write(tenant, dataset, points); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	meter.Add(r, "analytics.events", int64(len(points)))
	w.WriteHeader(http.StatusNoContent)
}
