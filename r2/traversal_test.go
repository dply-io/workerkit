package r2

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A key or bucket with a "." / ".." segment must never reach the S3 URL: a store that
// normalises the path would turn "t-a/b1/../../t-b/b1/x" into another tenant's object.
func TestDotSegmentsNeverReachS3(t *testing.T) {
	hit := false
	s3srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hit = true; w.WriteHeader(404) }))
	defer s3srv.Close()
	h := Handler{S3: &S3{Endpoint: s3srv.URL, Region: "r", AccessKey: "a", SecretKey: "s", Bucket: "bk"}, Resolve: func(tok string) (string, bool) { return "t-a", true }}
	for _, c := range []struct{ bucket, key string }{
		{"b1", "../../t-b/b1/secret"}, {"b1", "x/./y"}, {"b1", ".."}, {"../t-b/b1", "secret"}, {"b1/../../t-b/b1", "secret"}, {"..", "x"},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.Header.Set(hdrReq, `{"method":"head","object":"`+c.key+`"}`)
		r.Header.Set("Authorization", "Bearer x")
		r.Header.Set("X-Bucket", c.bucket)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 400 || hit {
			t.Fatalf("bucket %q key %q: status %d, reached S3: %v", c.bucket, c.key, w.Code, hit)
		}
	}
	// a key that merely contains dots is fine
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set(hdrReq, `{"method":"head","object":"a..b/.hidden/c.txt"}`)
	r.Header.Set("Authorization", "Bearer x")
	r.Header.Set("X-Bucket", "b1")
	h.ServeHTTP(httptest.NewRecorder(), r)
	if !hit || !strings.Contains("", "") {
		t.Fatal("a normal key must be passed to S3")
	}
}
