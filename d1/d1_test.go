package d1

import (
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// D1_SQLD_URL=http://127.0.0.1:18090 D1_SQLD_ADMIN_URL=http://127.0.0.1:18091 go test ./d1
// sqld: docker run -p 127.0.0.1:18090:8080 -p 127.0.0.1:18091:9090 ghcr.io/tursodatabase/libsql-server:latest \
//
//	sqld --http-listen-addr 0.0.0.0:8080 --admin-listen-addr 0.0.0.0:9090 --enable-namespaces
func handler(t *testing.T) Handler {
	d := os.Getenv("D1_SQLD_URL")
	if d == "" {
		t.Skip("D1_SQLD_URL not set")
	}
	return Handler{Hrana: &Hrana{Data: d, Admin: os.Getenv("D1_SQLD_ADMIN_URL")}, Resolve: func(tok string) (string, bool) { return "t-" + tok, tok != "" }}
}

func q(t *testing.T, h Handler, tok, db, path string, body any) []map[string]any {
	t.Helper()
	b, _ := json.Marshal(body)
	r := httptest.NewRequest("POST", path, strings.NewReader(string(b)))
	r.Header.Set("Authorization", "Bearer "+tok)
	r.Header.Set("X-Database", db)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	raw, _ := io.ReadAll(w.Result().Body)
	var arr []map[string]any
	if json.Unmarshal(raw, &arr) != nil {
		var one map[string]any
		json.Unmarshal(raw, &one)
		return []map[string]any{one}
	}
	return arr
}

func TestD1(t *testing.T) {
	h := handler(t)
	db := "test" + strconv.FormatInt(time.Now().UnixNano(), 36)
	if r := q(t, h, "a", db, "/query", dq{SQL: "CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT, score REAL, data BLOB)"}); r[0]["success"] != true {
		t.Fatalf("create: %v", r)
	}
	// run with bound params: insert returns changes + last_row_id
	r := q(t, h, "a", db, "/query", dq{SQL: "INSERT INTO users (name, score, data) VALUES (?, ?, ?)", Params: []any{"ann", 1.5, []any{1.0, 2.0, 255.0}}})
	m := r[0]["meta"].(map[string]any)
	if m["changes"].(float64) != 1 || m["last_row_id"].(float64) != 1 || m["changed_db"] != true {
		t.Fatalf("insert meta %v", m)
	}
	// batch: atomic, several results
	r = q(t, h, "a", db, "/query", []dq{{SQL: "INSERT INTO users (name) VALUES (?)", Params: []any{"bob"}}, {SQL: "INSERT INTO users (name) VALUES (?)", Params: []any{"cy"}}, {SQL: "SELECT count(*) AS n FROM users"}})
	if len(r) != 3 || r[2]["results"].([]any)[0].(map[string]any)["n"].(float64) != 3 {
		t.Fatalf("batch %v", r)
	}
	// a failing batch rolls everything back
	r = q(t, h, "a", db, "/query", []dq{{SQL: "INSERT INTO users (name) VALUES ('dan')"}, {SQL: "INSERT INTO nope VALUES (1)"}})
	if r[0]["success"] != false || !strings.Contains(r[0]["error"].(string), "nope") {
		t.Fatalf("failing batch %v", r)
	}
	n := q(t, h, "a", db, "/query", dq{SQL: "SELECT count(*) AS n FROM users"})[0]["results"].([]any)[0].(map[string]any)["n"]
	if n.(float64) != 3 {
		t.Fatalf("rollback failed, count %v", n)
	}
	// all / first: objects; raw: ROWS_AND_COLUMNS with blob, float, null
	all := q(t, h, "a", db, "/query?resultsFormat=ARRAY_OF_OBJECTS", dq{SQL: "SELECT * FROM users WHERE name = ?", Params: []any{"ann"}})
	row := all[0]["results"].([]any)[0].(map[string]any)
	if row["name"] != "ann" || row["score"].(float64) != 1.5 || len(row["data"].([]any)) != 3 || row["data"].([]any)[2].(float64) != 255 {
		t.Fatalf("all %v", row)
	}
	raw := q(t, h, "a", db, "/query?resultsFormat=ROWS_AND_COLUMNS", dq{SQL: "SELECT id, name, score FROM users ORDER BY id"})
	res := raw[0]["results"].(map[string]any)
	if cols := res["columns"].([]any); len(cols) != 3 || cols[1] != "name" || len(res["rows"].([]any)) != 3 || res["rows"].([]any)[1].([]any)[2] != nil {
		t.Fatalf("raw %v", res)
	}
	// exec: several statements, one per entry, blank lines skipped
	ex := q(t, h, "a", db, "/execute", []dq{{SQL: "CREATE TABLE t2 (x)"}, {SQL: "-- comment"}, {SQL: "INSERT INTO t2 VALUES (1)"}})
	if len(ex) != 2 || ex[0]["success"] != true {
		t.Fatalf("exec %v", ex)
	}
	if e := q(t, h, "a", db, "/query", dq{SQL: "  -- nothing"}); e[0]["error"] != "No SQL statements detected." {
		t.Fatalf("empty %v", e)
	}
	// another tenant's database of the same id is a different database
	if o := q(t, h, "b", db, "/query", dq{SQL: "SELECT * FROM users"}); o[0]["success"] != false {
		t.Fatalf("cross-tenant read: %v", o)
	}
}
