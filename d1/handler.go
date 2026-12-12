package d1

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/dply-io/workerkit/meter"
)

// Handler serves the D1 client's POST /query and /execute. Resolve maps the bearer token
// to a tenant; X-Database (injected by workerd) is the database id.
type Handler struct {
	Hrana   *Hrana
	Resolve func(token string) (tenant string, ok bool)
}

type dq struct {
	SQL    string `json:"sql"`
	Params []any  `json:"params"`
}

func (h Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	tenant, ok := h.Resolve(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	db := r.Header.Get("X-Database")
	if !ok || db == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if r.Method != "POST" || (r.URL.Path != "/query" && r.URL.Path != "/execute") {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 64<<20))
	if err != nil {
		fail(w, err)
		return
	}
	var queries []dq
	if len(body) > 0 && body[0] == '[' {
		err = json.Unmarshal(body, &queries)
	} else {
		var q dq
		if err = json.Unmarshal(body, &q); err == nil {
			queries = []dq{q}
		}
	}
	if err != nil {
		fail(w, err)
		return
	}
	var stmts []stmt
	for _, q := range queries { // blank statements are skipped, as D1 does
		if bannedStatement(q.SQL) {
			fail(w, errors.New("ATTACH, DETACH and VACUUM are not allowed"))
			return
		}
		if strings.TrimSpace(stripComments(q.SQL)) != "" {
			stmts = append(stmts, stmt{q.SQL, q.Params})
		}
	}
	if len(stmts) == 0 {
		fail(w, errNoSQL)
		return
	}
	res, err := h.Hrana.Run(Namespace(tenant, db), stmts)
	if err != nil {
		fail(w, err)
		return
	}
	for _, x := range res {
		meter.Add(r, "d1.rows_read", x.RowsRead)
		meter.Add(r, "d1.rows_written", x.RowsWrit)
	}
	format := r.URL.Query().Get("resultsFormat")
	out := make([]map[string]any, len(res))
	for i, x := range res {
		cols := make([]string, len(x.Cols))
		for j, c := range x.Cols {
			cols[j] = c.Name
		}
		rows := make([][]any, len(x.Rows))
		for j, row := range x.Rows {
			rows[j] = make([]any, len(row))
			for k, v := range row {
				rows[j][k] = fromHrana(v)
			}
		}
		var results any
		if format == "ROWS_AND_COLUMNS" {
			results = map[string]any{"columns": cols, "rows": rows}
		} else {
			objs := make([]map[string]any, len(rows))
			for j, row := range rows {
				objs[j] = map[string]any{}
				for k, v := range row {
					objs[j][cols[k]] = v
				}
			}
			results = objs
		}
		out[i] = map[string]any{"success": true, "results": results, "meta": map[string]any{
			"served_by": "dply-base.libsql", "duration": x.Millis, "changes": x.Affected, "last_row_id": x.LastRowID,
			"changed_db": x.Affected > 0, "size_after": 0, "rows_read": x.RowsRead, "rows_written": x.RowsWrit}}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(out)
}

type noSQL struct{}

func (noSQL) Error() string { return "No SQL statements detected." }

var errNoSQL error = noSQL{}

// fail answers like D1: HTTP 200 with success:false and the message.
func fail(w http.ResponseWriter, err error) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"success": false, "error": err.Error()})
}

func stripComments(s string) string {
	var b strings.Builder
	for _, l := range strings.Split(s, "\n") {
		if t := strings.TrimSpace(l); !strings.HasPrefix(t, "--") {
			b.WriteString(l + "\n")
		}
	}
	return b.String()
}

// bannedStatement reports whether any statement of sql starts with ATTACH, DETACH or VACUUM:
// ATTACH reads another database file of the sqld host (another tenant's namespace), VACUUM INTO
// writes one, and D1 has neither. Comments, quotes and ';' are walked so none hides one.
func bannedStatement(sql string) bool {
	start := true
	for i := 0; i < len(sql); {
		c := sql[i]
		switch {
		case c == '-' && strings.HasPrefix(sql[i:], "--"):
			for i < len(sql) && sql[i] != '\n' {
				i++
			}
		case c == '/' && strings.HasPrefix(sql[i:], "/*"):
			if j := strings.Index(sql[i+2:], "*/"); j >= 0 {
				i += j + 4
			} else {
				i = len(sql)
			}
		case c == '\'' || c == '"' || c == '`' || c == '[':
			if start { // no statement starts with a quoted token
				return true
			}
			end := c
			if c == '[' {
				end = ']'
			}
			i++
			for i < len(sql) && sql[i] != end {
				i++
			}
			i++
			start = false
		case c == ';':
			start = true
			i++
		case c == ' ' || c >= '\t' && c <= '\r': // SQLite's whitespace: 0x09-0x0D and 0x20 (includes \v)
			i++
		default:
			j := i
			for j < len(sql) && (sql[j] == '_' || sql[j] >= '0' && sql[j] <= '9' || sql[j] >= 'a' && sql[j] <= 'z' || sql[j] >= 'A' && sql[j] <= 'Z') {
				j++
			}
			if start {
				if j == i { // not a word (control byte, non-ASCII, quote...): no SQL statement starts so; fail closed
					return true
				}
				switch strings.ToLower(sql[i:max(j, i+1)]) {
				case "attach", "detach", "vacuum":
					return true
				}
			}
			i = max(j, i+1)
			start = false
		}
	}
	return false
}
