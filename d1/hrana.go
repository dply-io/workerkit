// Package d1 implements Workers D1: the HTTP protocol of workerd's built-in D1 client
// (POST /query and /execute), over libSQL's sqld through its Hrana-over-HTTP API.
package d1

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Hrana talks to sqld started with --enable-namespaces: one namespace (one SQLite
// database file) per tenant and D1 database. Data is the HTTP API (--http-listen-addr),
// Admin the admin API (--admin-listen-addr) used to create namespaces.
type Hrana struct {
	Data, Admin string // http://127.0.0.1:18090, http://127.0.0.1:18091
	Domain      string // the Host suffix sqld routes namespaces by, default ".local"
	HTTP        *http.Client

	mu   sync.Mutex
	made map[string]bool
}

var slugRe = regexp.MustCompile(`[^a-z0-9]+`)

// Namespace names the sqld namespace for a tenant's database: readable slug plus a hash,
// so two ids that differ only in punctuation never collide.
func Namespace(tenant, db string) string {
	sum := sha256.Sum256([]byte(tenant + "\x00" + db))
	slug := strings.Trim(slugRe.ReplaceAllString(strings.ToLower(db), "-"), "-")
	if len(slug) > 24 {
		slug = slug[:24]
	}
	return "d1-" + slug + "-" + hex.EncodeToString(sum[:6])
}

type stmt struct {
	SQL  string
	Args []any // JSON-decoded D1 params: float64, string, nil, []any (bytes)
}

type hranaResult struct {
	Cols []struct{ Name string }
	Rows [][]map[string]any
	// affected_row_count etc. arrive as numbers or strings
	Affected  int64
	LastRowID int64
	RowsRead  int64
	RowsWrit  int64
	Millis    float64
}

func (h *Hrana) client() *http.Client {
	if h.HTTP != nil {
		return h.HTTP
	}
	return &http.Client{Timeout: 30 * time.Second}
}

func (h *Hrana) post(base, path, host string, body any, out any) (int, error) {
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", base+path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	if host != "" {
		req.Host = host
	}
	res, err := h.client().Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	rb, _ := io.ReadAll(io.LimitReader(res.Body, 256<<20))
	if res.StatusCode >= 300 {
		return res.StatusCode, fmt.Errorf("sqld %s: %d %s", path, res.StatusCode, strings.TrimSpace(string(rb)))
	}
	if out != nil {
		return res.StatusCode, json.Unmarshal(rb, out)
	}
	return res.StatusCode, nil
}

func (h *Hrana) ensure(ns string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.made[ns] {
		return nil
	}
	code, err := h.post(h.Admin, "/v1/namespaces/"+ns+"/create", "", map[string]any{}, nil)
	if err != nil && code != 409 && !(code == 400 && strings.Contains(err.Error(), "already exists")) { // sqld says 400 or 409 for an existing namespace
		return err
	}
	if h.made == nil {
		h.made = map[string]bool{}
	}
	h.made[ns] = true
	return nil
}

// Destroy deletes the namespace (the whole database) through sqld's admin API. A missing one is not an error.
func (h *Hrana) Destroy(ns string) error {
	req, _ := http.NewRequest("DELETE", h.Admin+"/v1/namespaces/"+ns, nil)
	res, err := h.client().Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<16))
	h.mu.Lock()
	delete(h.made, ns)
	h.mu.Unlock()
	if res.StatusCode >= 300 && res.StatusCode != 404 {
		return fmt.Errorf("sqld destroy: %d %s", res.StatusCode, strings.TrimSpace(string(b)))
	}
	return nil
}

func hranaArg(v any) map[string]any {
	switch x := v.(type) {
	case nil:
		return map[string]any{"type": "null"}
	case string:
		return map[string]any{"type": "text", "value": x}
	case float64:
		if x == float64(int64(x)) && x > -9e15 && x < 9e15 {
			return map[string]any{"type": "integer", "value": strconv.FormatInt(int64(x), 10)}
		}
		return map[string]any{"type": "float", "value": x}
	case bool:
		if x {
			return map[string]any{"type": "integer", "value": "1"}
		}
		return map[string]any{"type": "integer", "value": "0"}
	case []any: // a byte array
		b := make([]byte, len(x))
		for i, e := range x {
			f, _ := e.(float64)
			b[i] = byte(f)
		}
		return map[string]any{"type": "blob", "base64": base64.RawStdEncoding.EncodeToString(b)}
	}
	return map[string]any{"type": "null"}
}

func fromHrana(v map[string]any) any {
	switch v["type"] {
	case "integer":
		n, _ := strconv.ParseInt(fmt.Sprint(v["value"]), 10, 64)
		return n
	case "float":
		return v["value"]
	case "text":
		return v["value"]
	case "blob":
		s, _ := v["base64"].(string)
		b, _ := base64.RawStdEncoding.DecodeString(strings.TrimRight(s, "="))
		out := make([]int, len(b))
		for i, c := range b {
			out[i] = int(c)
		}
		return out
	}
	return nil
}

func toStmt(s stmt) map[string]any {
	args := make([]map[string]any, len(s.Args))
	for i, a := range s.Args {
		args[i] = hranaArg(a)
	}
	return map[string]any{"sql": s.SQL, "args": args}
}

// Run executes the statements in one transaction (all or nothing) in namespace ns.
func (h *Hrana) Run(ns string, stmts []stmt) ([]hranaResult, error) {
	if err := h.ensure(ns); err != nil {
		return nil, err
	}
	n := len(stmts)
	steps := []map[string]any{{"stmt": map[string]any{"sql": "BEGIN"}}}
	for i, s := range stmts {
		steps = append(steps, map[string]any{"stmt": toStmt(s), "condition": map[string]any{"type": "ok", "step": i}})
	}
	steps = append(steps,
		map[string]any{"stmt": map[string]any{"sql": "COMMIT"}, "condition": map[string]any{"type": "ok", "step": n}},
		map[string]any{"stmt": map[string]any{"sql": "ROLLBACK"}, "condition": map[string]any{"type": "not", "cond": map[string]any{"type": "ok", "step": n + 1}}})
	var out struct {
		Results []struct {
			Type     string
			Response struct {
				Result struct {
					StepResults []*struct {
						Cols []struct{ Name string }
						Rows [][]map[string]any
						Aff  int64        `json:"affected_row_count"`
						Last *json.Number `json:"last_insert_rowid"`
						RR   int64        `json:"rows_read"`
						RW   int64        `json:"rows_written"`
						Ms   float64      `json:"query_duration_ms"`
					} `json:"step_results"`
					StepErrors []*struct{ Message string } `json:"step_errors"`
				}
			}
			Error *struct{ Message string }
		}
	}
	host := ns + cmpDomain(h.Domain)
	if _, err := h.post(h.Data, "/v2/pipeline", host, map[string]any{"requests": []any{
		map[string]any{"type": "batch", "batch": map[string]any{"steps": steps}}, map[string]any{"type": "close"}}}, &out); err != nil {
		return nil, err
	}
	if len(out.Results) == 0 {
		return nil, fmt.Errorf("sqld: empty pipeline response")
	}
	r0 := out.Results[0]
	if r0.Error != nil {
		return nil, fmt.Errorf("%s", r0.Error.Message)
	}
	sr, se := r0.Response.Result.StepResults, r0.Response.Result.StepErrors
	for i := 0; i <= n+1 && i < len(se); i++ { // BEGIN, statements, COMMIT
		if se[i] != nil {
			return nil, fmt.Errorf("%s", se[i].Message)
		}
	}
	res := make([]hranaResult, n)
	for i := range res {
		s := sr[i+1]
		if s == nil {
			return nil, fmt.Errorf("statement %d did not run", i)
		}
		res[i] = hranaResult{Rows: s.Rows, Affected: s.Aff, RowsRead: s.RR, RowsWrit: s.RW, Millis: s.Ms}
		for _, c := range s.Cols {
			res[i].Cols = append(res[i].Cols, struct{ Name string }{c.Name})
		}
		if s.Last != nil {
			res[i].LastRowID, _ = s.Last.Int64()
		}
	}
	return res, nil
}

func cmpDomain(d string) string {
	if d == "" {
		return ".local"
	}
	return d
}

// Stmt is one SQL statement with bound parameters (numbers, strings, nil, byte arrays).
type Stmt struct {
	SQL  string
	Args []any
}

// QueryResult is one statement's answer.
type QueryResult struct {
	Columns  []string
	Rows     [][]any
	Affected int64
}

// Query runs statements in one transaction in the sqld namespace ns (created on first use) and
// returns each statement's rows. It is the entry point for other packages that keep their data
// in libSQL (Analytics Engine).
func (h *Hrana) Query(ns string, stmts ...Stmt) ([]QueryResult, error) {
	in := make([]stmt, len(stmts))
	for i, s := range stmts {
		in[i] = stmt{s.SQL, s.Args}
	}
	res, err := h.Run(ns, in)
	if err != nil {
		return nil, err
	}
	out := make([]QueryResult, len(res))
	for i, r := range res {
		for _, c := range r.Cols {
			out[i].Columns = append(out[i].Columns, c.Name)
		}
		for _, row := range r.Rows {
			vals := make([]any, len(row))
			for j, v := range row {
				vals[j] = fromHrana(v)
			}
			out[i].Rows = append(out[i].Rows, vals)
		}
		out[i].Affected = r.Affected
	}
	return out, nil
}
