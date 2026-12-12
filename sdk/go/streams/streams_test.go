package streams

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"
)

func TestRequests(t *testing.T) {
	type seen struct{ method, query, auth, ct, seq, closed, pid, pepoch, pseq, body string }
	var got seen
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		h := r.Header
		got = seen{r.Method, r.URL.RawQuery, h.Get("Authorization"), h.Get("Content-Type"), h.Get("Stream-Seq"), h.Get("Stream-Closed"), h.Get("Producer-Id"), h.Get("Producer-Epoch"), h.Get("Producer-Seq"), string(b)}
		w.Header().Set("Stream-Next-Offset", "0000_0007")
		switch r.URL.Query().Get("offset") {
		case "missing":
			http.Error(w, "no stream", 404)
		case "empty":
			w.Header().Set("Stream-Up-To-Date", "true")
			w.Header().Set("Stream-Cursor", "42")
			w.WriteHeader(204)
		case "-1":
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `[{"n":1},{"n":2}]`)
		default:
			switch r.Method {
			case http.MethodPut:
				w.WriteHeader(201)
			case http.MethodPost:
				if h.Get("Producer-Id") != "" {
					w.WriteHeader(204)
				}
			}
		}
	}))
	defer srv.Close()
	s := Open(srv.URL+"/s", WithToken("tok"))
	ctx := context.Background()

	if m, created, err := s.Create(ctx, CreateOpts{ContentType: "application/json", TTL: 60}); err != nil || !created || m.NextOffset != "0000_0007" {
		t.Fatalf("create %+v %v %v", m, created, err)
	}
	if got.method != "PUT" || got.ct != "application/json" || got.auth != "Bearer tok" {
		t.Errorf("create sent %+v", got)
	}
	r, err := s.AppendJSON(ctx, map[string]int{"n": 1}, AppendOpts{Seq: "a", Producer: &Producer{"p", 1, 3}, Close: true})
	if err != nil || r.Duplicate {
		t.Fatal(err)
	}
	want := seen{"POST", "", "Bearer tok", "application/json", "a", "true", "p", "1", "3", `{"n":1}`}
	if got != want {
		t.Errorf("append sent %+v", got)
	}
	p, err := s.Read(ctx, "-1", ReadOpts{})
	if err != nil || len(p.Items) != 2 || string(p.Items[1]) != `{"n":2}` || p.NextOffset != "0000_0007" {
		t.Fatalf("read %+v %v", p, err)
	}
	p, err = s.Read(ctx, "empty", ReadOpts{Live: "long-poll", Cursor: "9"})
	if err != nil || !p.UpToDate || p.Cursor != "42" || p.Data != nil {
		t.Fatalf("long-poll 204 %+v %v", p, err)
	}
	if got.query != "cursor=9&live=long-poll&offset=empty" {
		t.Errorf("query %q", got.query)
	}
	var he *HTTPError
	if _, err := s.Read(ctx, "missing", ReadOpts{}); !errors.As(err, &he) || he.Status != 404 {
		t.Errorf("404: %v", err)
	}
}

func TestTail(t *testing.T) {
	polls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		polls++
		off := r.URL.Query().Get("offset")
		w.Header().Set("Content-Type", "application/json")
		switch polls {
		case 1: // from=now
			if off != "now" {
				t.Errorf("first offset %q", off)
			}
			w.Header().Set("Stream-Next-Offset", "o1")
			fmt.Fprint(w, `["a","b"]`)
		case 2:
			if off != "o1" {
				t.Errorf("second offset %q", off)
			}
			w.Header().Set("Stream-Next-Offset", "o2")
			w.Header().Set("Stream-Closed", "true")
			fmt.Fprint(w, `["c"]`)
		}
	}))
	defer srv.Close()
	var got []string
	err := Open(srv.URL).Tail(context.Background(), "now", func(r Record) error { got = append(got, string(r.Data)); return nil })
	if err != nil || !reflect.DeepEqual(got, []string{`"a"`, `"b"`, `"c"`}) {
		t.Fatalf("%v %v", got, err)
	}
}

func TestSSE(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "live=sse&offset=-1" {
			t.Errorf("query %q", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: data\ndata: line1\ndata: line2\n\nevent: control\ndata: {\"streamNextOffset\":\"o9\",\"upToDate\":true}\n\n")
	}))
	defer srv.Close()
	var evs []SSEEvent
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := Open(srv.URL).SSE(ctx, "-1", func(e SSEEvent) error { evs = append(evs, e); return nil }); err != nil {
		t.Fatal(err)
	}
	if len(evs) != 2 || string(evs[0].Data) != "line1\nline2" || evs[1].Control.StreamNextOffset != "o9" || !evs[1].Control.UpToDate {
		t.Fatalf("%+v", evs)
	}
}
