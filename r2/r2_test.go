package r2

import (
	"bytes"
	"crypto/md5"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// R2_S3_ENDPOINT=http://127.0.0.1:8333 go test ./r2   (the local SeaweedFS from neon/docker-compose.s3.yml)
func testHandler(t *testing.T) Handler {
	ep := os.Getenv("R2_S3_ENDPOINT")
	if ep == "" {
		t.Skip("R2_S3_ENDPOINT not set")
	}
	s3 := &S3{Endpoint: ep, Region: "us-east-1", AccessKey: "local", SecretKey: "local", Bucket: "workers-r2-test"}
	if err := s3.MakeBucket(); err != nil {
		t.Fatal(err)
	}
	return Handler{S3: s3, Resolve: func(tok string) (string, bool) { return "t-" + tok, tok != "" }}
}

type reply struct {
	code int
	meta map[string]any
	body []byte
	hdr  http.Header
}

func call(t *testing.T, h Handler, tok, method string, req map[string]any, value string) reply {
	t.Helper()
	rb, _ := json.Marshal(req)
	var r *http.Request
	if method == "GET" {
		r = httptest.NewRequest("GET", "/", nil)
		r.Header.Set(hdrReq, string(rb))
	} else {
		r = httptest.NewRequest("PUT", "/", bytes.NewReader(append(rb, value...)))
		r.Header.Set(hdrSize, strconv.Itoa(len(rb)))
	}
	r.Header.Set("Authorization", "Bearer "+tok)
	r.Header.Set("X-Bucket", "b1")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	out := reply{code: w.Code, hdr: w.Result().Header}
	b, _ := io.ReadAll(w.Result().Body)
	if n, err := strconv.Atoi(out.hdr.Get(hdrSize)); err == nil && n <= len(b) {
		json.Unmarshal(b[:n], &out.meta)
		out.body = b[n:]
	}
	return out
}

func TestR2(t *testing.T) {
	h := testHandler(t)
	k := "d/" + strconv.FormatInt(time.Now().UnixNano(), 36) // fresh prefix per run
	sum := md5.Sum([]byte("hello world"))

	put := call(t, h, "a", "PUT", map[string]any{"method": "put", "object": k + "/hello.txt", "httpFields": map[string]any{"contentType": "text/plain"},
		"customFields": []map[string]string{{"k": "who", "v": "tom"}}, "md5": base64.StdEncoding.EncodeToString(sum[:])}, "hello world")
	if put.code != 200 || put.meta["size"].(float64) != 11 {
		t.Fatalf("put %+v", put)
	}
	g := call(t, h, "a", "GET", map[string]any{"method": "get", "object": k + "/hello.txt"}, "")
	cf := g.meta["customFields"].([]any)
	if string(g.body) != "hello world" || g.meta["httpFields"].(map[string]any)["contentType"] != "text/plain" || cf[0].(map[string]any)["v"] != "tom" || g.meta["etag"] == "" {
		t.Fatalf("get %+v %s", g.meta, g.body)
	}
	hd := call(t, h, "a", "GET", map[string]any{"method": "head", "object": k + "/hello.txt"}, "")
	if hd.code != 200 || hd.meta["size"].(float64) != 11 || len(hd.body) != 0 {
		t.Fatalf("head %+v", hd)
	}
	rg := call(t, h, "a", "GET", map[string]any{"method": "get", "object": k + "/hello.txt", "range": map[string]any{"offset": 6, "length": 5}}, "")
	if string(rg.body) != "world" || rg.meta["range"].(map[string]any)["offset"].(float64) != 6 {
		t.Fatalf("range %+v %s", rg.meta, rg.body)
	}
	sf := call(t, h, "a", "GET", map[string]any{"method": "get", "object": k + "/hello.txt", "rangeHeader": "bytes=-3"}, "")
	if string(sf.body) != "rld" {
		t.Fatalf("suffix %q", sf.body)
	}
	if c := call(t, h, "a", "GET", map[string]any{"method": "get", "object": k + "/nope"}, "").code; c != 404 {
		t.Fatalf("missing: %d", c)
	}
	if r := call(t, h, "a", "GET", map[string]any{"method": "get", "object": k + "/hello.txt", "range": map[string]any{"offset": 99}}, ""); r.code != 416 {
		t.Fatalf("bad range: %d", r.code)
	}
	// conditions: etagDoesNotMatch with the current etag fails (412 + object), a put onlyIf etagMatches wrong fails
	etag := g.meta["etag"].(string)
	if r := call(t, h, "a", "GET", map[string]any{"method": "get", "object": k + "/hello.txt", "onlyIf": map[string]any{"etagDoesNotMatch": []map[string]string{{"type": "strong", "value": etag}}}}, ""); r.code != 412 || r.meta["name"] != k+"/hello.txt" {
		t.Fatalf("onlyIf get: %+v", r)
	}
	if r := call(t, h, "a", "PUT", map[string]any{"method": "put", "object": k + "/hello.txt", "onlyIf": map[string]any{"etagMatches": []map[string]string{{"type": "strong", "value": "zzz"}}}}, "x"); r.code != 412 {
		t.Fatalf("onlyIf put: %d", r.code)
	}
	// bad checksum is refused and nothing is left behind
	if r := call(t, h, "a", "PUT", map[string]any{"method": "put", "object": k + "/bad", "sha256": strings.Repeat("0", 64)}, "data"); r.code != 400 {
		t.Fatalf("bad sha256: %d", r.code)
	}
	if c := call(t, h, "a", "GET", map[string]any{"method": "head", "object": k + "/bad"}, "").code; c != 404 {
		t.Fatalf("bad object kept: %d", c)
	}
	// list: sorted, prefix, delimiter, cursor paging
	for _, n := range []string{"x/1", "x/2", "x/3", "y"} {
		call(t, h, "a", "PUT", map[string]any{"method": "put", "object": k + "/" + n}, n)
	}
	l := call(t, h, "a", "GET", map[string]any{"method": "list", "prefix": k + "/x/", "limit": 2}, "")
	objs := l.meta["objects"].([]any)
	if len(objs) != 2 || l.meta["truncated"] != true || objs[0].(map[string]any)["name"] != k+"/x/1" {
		t.Fatalf("list %+v", l.meta)
	}
	l2 := call(t, h, "a", "GET", map[string]any{"method": "list", "prefix": k + "/x/", "limit": 2, "cursor": l.meta["cursor"]}, "")
	if o := l2.meta["objects"].([]any); len(o) != 1 || o[0].(map[string]any)["name"] != k+"/x/3" || l2.meta["truncated"] != false {
		t.Fatalf("list 2 %+v", l2.meta)
	}
	d := call(t, h, "a", "GET", map[string]any{"method": "list", "prefix": k + "/", "delimiter": "/"}, "")
	if p := d.meta["delimitedPrefixes"].([]any); len(p) != 1 || p[0] != k+"/x/" || len(d.meta["objects"].([]any)) != 2 { // hello.txt and y
		t.Fatalf("delimiter %+v", d.meta)
	}
	// another tenant sees nothing
	if c := call(t, h, "b", "GET", map[string]any{"method": "head", "object": k + "/hello.txt"}, "").code; c != 404 {
		t.Fatalf("cross-tenant: %d", c)
	}
	// multipart: two parts (S3 wants >= 5 MiB for all but the last)
	big := strings.Repeat("a", 5<<20)
	mk := call(t, h, "a", "PUT", map[string]any{"method": "createMultipartUpload", "object": k + "/mp", "httpFields": map[string]any{"contentType": "application/x-big"}}, "")
	up := mk.meta["uploadId"].(string)
	p1 := call(t, h, "a", "PUT", map[string]any{"method": "uploadPart", "object": k + "/mp", "uploadId": up, "partNumber": 1}, big)
	p2 := call(t, h, "a", "PUT", map[string]any{"method": "uploadPart", "object": k + "/mp", "uploadId": up, "partNumber": 2}, "tail")
	if p1.code != 200 || p2.code != 200 {
		t.Fatalf("parts %d %d", p1.code, p2.code)
	}
	done := call(t, h, "a", "PUT", map[string]any{"method": "completeMultipartUpload", "object": k + "/mp", "uploadId": up,
		"parts": []map[string]any{{"etag": p1.meta["etag"], "part": 1}, {"etag": p2.meta["etag"], "part": 2}}}, "")
	if done.code != 200 || done.meta["size"].(float64) != float64(len(big)+4) || !strings.Contains(done.meta["etag"].(string), "-2") {
		t.Fatalf("complete %d %+v", done.code, done.meta)
	}
	tail := call(t, h, "a", "GET", map[string]any{"method": "get", "object": k + "/mp", "range": map[string]any{"suffix": 4}}, "")
	if string(tail.body) != "tail" || done.meta["httpFields"].(map[string]any)["contentType"] != "application/x-big" {
		t.Fatalf("mp read %q", tail.body)
	}
	ab := call(t, h, "a", "PUT", map[string]any{"method": "createMultipartUpload", "object": k + "/ab"}, "")
	call(t, h, "a", "PUT", map[string]any{"method": "abortMultipartUpload", "object": k + "/ab", "uploadId": ab.meta["uploadId"]}, "")
	if r := call(t, h, "a", "PUT", map[string]any{"method": "uploadPart", "object": k + "/ab", "uploadId": ab.meta["uploadId"], "partNumber": 1}, "x"); r.code != 400 {
		t.Fatalf("part after abort: %d", r.code)
	}
	// delete one and many
	call(t, h, "a", "PUT", map[string]any{"method": "delete", "objects": []string{k + "/x/1", k + "/x/2", k + "/mp", k + "/y", k + "/x/3", k + "/hello.txt"}}, "")
	if l := call(t, h, "a", "GET", map[string]any{"method": "list", "prefix": k + "/"}, ""); len(l.meta["objects"].([]any)) != 0 {
		t.Fatalf("after delete %+v", l.meta)
	}
}
