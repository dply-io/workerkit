package analytics

import (
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dply-io/workerkit/d1"
)

func store(t *testing.T) *Store {
	u := os.Getenv("D1_SQLD_URL")
	if u == "" {
		t.Skip("D1_SQLD_URL not set")
	}
	return &Store{Hrana: &d1.Hrana{Data: u, Admin: os.Getenv("D1_SQLD_ADMIN_URL")}}
}

func str(s string) *string { return &s }

func TestWriteAndQuery(t *testing.T) {
	s := store(t)
	run := strconv.FormatInt(time.Now().UnixNano(), 36)
	h := Handler{Store: s, Resolve: func(tok string) (string, bool) { return "t-" + run + tok, tok != "" }}
	post := func(tok, dataset, body string) int {
		r := httptest.NewRequest("POST", "/write", strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+tok)
		r.Header.Set("X-Dataset", dataset)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	if c := post("", "hits", `{}`); c != 401 {
		t.Fatalf("no token: %d", c)
	}
	if c := post("x", "hits; DROP TABLE x", `{"indexes":["a"]}`); c != 400 {
		t.Fatalf("a dataset name with SQL in it: %d", c)
	}
	body := `[{"indexes":["home"],"blobs":["Mozilla","ad",null],"doubles":[1,12.5]},{"indexes":["home"],"blobs":["curl"],"doubles":[1]},{"indexes":["docs"],"doubles":[1,3]}]`
	if c := post("x", "hits", body); c != 204 {
		t.Fatalf("write: %d", c)
	}
	out, err := s.Query("t-"+run+"x", "SELECT index1, COUNT(*) AS n, SUM(double1) AS d1, MAX(double2) AS slow FROM hits GROUP BY index1 ORDER BY n DESC", 0)
	if err != nil {
		t.Fatal(err)
	}
	rows := out["data"].([]map[string]any)
	if len(rows) != 2 || rows[0]["index1"] != "home" || rows[0]["n"] != int64(2) || rows[0]["slow"] != 12.5 || rows[1]["index1"] != "docs" {
		t.Fatalf("rows: %v", rows)
	}
	// the Cloudflare column names exist, unused ones are null
	out, _ = s.Query("t-"+run+"x", "SELECT blob1, blob2, blob3, double2, _sample_interval, timestamp FROM hits WHERE index1 = 'home' AND blob2 IS NOT NULL", 0)
	r := out["data"].([]map[string]any)[0]
	if r["blob1"] != "Mozilla" || r["blob2"] != "ad" || r["blob3"] != nil || r["_sample_interval"] != int64(1) || r["timestamp"] == nil {
		t.Fatalf("columns: %v", r)
	}
	// the limit is applied
	if out, _ := s.Query("t-"+run+"x", "SELECT * FROM hits", 1); out["rows"] != 1 {
		t.Fatalf("limit: %v", out["rows"])
	}
	// another tenant has no such dataset
	if _, err := s.Query("t-"+run+"other", "SELECT * FROM hits", 0); err == nil {
		t.Fatal("another tenant read this tenant's dataset")
	}
	// limits on a data point
	big := strings.Repeat("x", 17<<10)
	for name, p := range map[string]Point{
		"two indexes":   {Indexes: []string{"a", "b"}},
		"long index":    {Indexes: []string{strings.Repeat("i", 97)}},
		"21 blobs":      {Blobs: make([]*string, 21)},
		"21 doubles":    {Doubles: make([]float64, 21)},
		"17 KB of text": {Blobs: []*string{&big}},
	} {
		if err := s.Write("t-"+run+"x", "hits", []Point{p}); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestQueryIsReadOnly(t *testing.T) {
	s := &Store{Hrana: &d1.Hrana{Data: "http://127.0.0.1:1"}} // never reached: the guard refuses first
	for _, bad := range []string{
		"DROP TABLE hits", "INSERT INTO hits (timestamp) VALUES (1)", "SELECT 1; DROP TABLE hits", "DELETE FROM hits",
		"WITH x AS (DELETE FROM hits RETURNING *) SELECT * FROM x", "SELECT load_extension('x')", "PRAGMA table_info(hits)",
		"ATTACH DATABASE 'x' AS y", "UPDATE hits SET index1 = 'z'", "  ", "SELECT * FROM hits; SELECT 1",
	} {
		if _, err := s.Query("t", bad, 0); err == nil || !strings.Contains(err.Error(), "SELECT") {
			t.Errorf("%q was not refused by the guard: %v", bad, err)
		}
	}
}
