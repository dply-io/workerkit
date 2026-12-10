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
