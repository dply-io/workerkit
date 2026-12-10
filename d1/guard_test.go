package d1

import (
	"net/http/httptest"
	"strings"
	"testing"
)

// ATTACH names another database file (another tenant's namespace); VACUUM INTO writes a file.
// Neither is D1, so the handler refuses them before sqld sees them, however they are hidden.
func TestHandlerRefusesAttachAndVacuum(t *testing.T) {
	h := Handler{Hrana: &Hrana{Data: "http://127.0.0.1:1", Admin: "http://127.0.0.1:1"}, Resolve: func(string) (string, bool) { return "t", true }}
	for _, sql := range []string{
		"ATTACH DATABASE '/data/dbs/d1-x-abc/data' AS o",
		"  attach 'x' as o",
		"-- hi\nATTACH 'x' AS o",
		"/* c */ attach 'x' AS o",
		"SELECT 1; ATTACH 'x' AS o",
		"SELECT ';'; detach o",
		"VACUUM INTO '/tmp/x'",
	} {
		r := httptest.NewRequest("POST", "/query", strings.NewReader(`{"sql":`+quote(sql)+`}`))
		r.Header.Set("Authorization", "Bearer x")
		r.Header.Set("X-Database", "db")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if !strings.Contains(w.Body.String(), "not allowed") {
			t.Errorf("%q: %s", sql, w.Body.String())
		}
	}
	for _, sql := range []string{"INSERT INTO t VALUES ('attach me; attach')", "SELECT 'a;b' -- attach"} {
		if bannedStatement(sql) {
			t.Errorf("%q is an ordinary statement", sql)
		}
	}
}

func quote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(s) + `"`
}

func TestBannedStatementTable(t *testing.T) {
	for sql, want := range map[string]bool{
		"\vATTACH 'x' AS y":                    true,
		"SELECT 1;\v\fDETACH y":                true,
		"\x00ATTACH 'x' AS y":                  true,
		" ATTACH 'x' AS y":                     true,
		"\x01 SELECT 1":                        true,
		"/*a*/\v/*b*/ATTACH 'x' AS y":          true,
		"SELECT 1; ATTACH 'x' AS y":            true,
		"select 1;attach 'x' as y":             true,
		"'x'; SELECT 1":                        true,
		"VACUUM INTO '/tmp/x'":                 true,
		"INSERT INTO t VALUES ('attach')":      false,
		"SELECT 'attach'; SELECT \"detach\"":   false,
		"SELECT 1 -- attach":                   false,
		"\v SELECT * FROM t":                   false,
		"INSERT INTO t(a) VALUES (1);":         false,
		"WITH c AS (SELECT 1) SELECT * FROM c": false,
		"EXPLAIN SELECT 1":                     false,
		"SELECT 1; SELECT 2;\n":                false,
	} {
		if got := bannedStatement(sql); got != want {
			t.Errorf("%q: banned=%v want %v", sql, got, want)
		}
	}
}
