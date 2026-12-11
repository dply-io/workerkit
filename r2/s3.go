// Package r2 implements Workers R2: the HTTP protocol workerd's r2Bucket binding speaks,
// over any S3-compatible store (DO Spaces, MinIO, SeaweedFS) with hand-rolled SigV4.
package r2

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// S3 is a path-style S3 client for one bucket.
type S3 struct {
	Endpoint  string // http://127.0.0.1:8333 or https://nyc3.digitaloceanspaces.com
	Region    string // us-east-1, nyc3
	AccessKey string
	SecretKey string
	Bucket    string
	HTTP      *http.Client
}

// s3Error is an S3 error response.
type s3Error struct {
	Status int
	Code   string
}

func (e *s3Error) Error() string { return fmt.Sprintf("s3: %d %s", e.Status, e.Code) }

// do sends a signed request. The payload is not hashed (UNSIGNED-PAYLOAD), so large
// bodies stream; TLS protects them in transit. Non-2xx answers become *s3Error.
func (c *S3) do(method, key string, q url.Values, hdr http.Header, body io.Reader, length int64) (*http.Response, error) {
	u := c.Endpoint + "/" + c.Bucket + "/" + encodePath(key)
	if len(q) > 0 {
		u += "?" + canonicalQuery(q)
	}
	req, err := http.NewRequest(method, u, body)
	if err != nil {
		return nil, err
	}
	for k, v := range hdr {
		req.Header[k] = v
	}
	if body != nil {
		req.ContentLength = length
	}
	req.Header.Set("x-amz-content-sha256", "UNSIGNED-PAYLOAD")
	Sign(req, c.AccessKey, c.SecretKey, c.Region, "s3", time.Now())
	hc := c.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	res, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode >= 300 {
		defer res.Body.Close()
		e := &s3Error{Status: res.StatusCode}
		if method != "HEAD" {
			var x struct{ Code string }
			b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<16))
			xml.Unmarshal(b, &x)
			e.Code = x.Code
		}
		return nil, e
	}
	return res, nil
}

// Sign adds an AWS Signature Version 4 Authorization header (and x-amz-date) to req.
// It signs host, content-md5, content-type and every x-amz-* header present.
func Sign(req *http.Request, accessKey, secret, region, service string, now time.Time) {
	now = now.UTC()
	amzDate := now.Format("20060102T150405Z")
	day := now.Format("20060102")
	req.Header.Set("x-amz-date", amzDate)

	names := []string{"host"}
	vals := map[string]string{"host": req.Host}
	if req.Host == "" {
		vals["host"] = req.URL.Host
	}
	for k, v := range req.Header {
		l := strings.ToLower(k)
		if strings.HasPrefix(l, "x-amz-") || l == "content-md5" || l == "content-type" {
			names = append(names, l)
			vals[l] = strings.Join(trimAll(v), ",")
		}
	}
	sort.Strings(names)
	var ch strings.Builder
	for _, n := range names {
		ch.WriteString(n + ":" + vals[n] + "\n")
	}
	signed := strings.Join(names, ";")
	payload := req.Header.Get("x-amz-content-sha256")
	if payload == "" {
		payload = hex.EncodeToString(sum(nil))
	}
	canonical := strings.Join([]string{req.Method, canonicalPath(req.URL), canonicalQuery(req.URL.Query()), ch.String(), signed, payload}, "\n")
	scope := day + "/" + region + "/" + service + "/aws4_request"
	toSign := "AWS4-HMAC-SHA256\n" + amzDate + "\n" + scope + "\n" + hex.EncodeToString(sum([]byte(canonical)))
	k := hmacSHA([]byte("AWS4"+secret), day)
	k = hmacSHA(k, region)
	k = hmacSHA(k, service)
	k = hmacSHA(k, "aws4_request")
	sig := hex.EncodeToString(hmacSHA(k, toSign))
	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+accessKey+"/"+scope+", SignedHeaders="+signed+", Signature="+sig)
}

func trimAll(v []string) []string {
	out := make([]string, len(v))
	for i, s := range v {
		out[i] = strings.Join(strings.Fields(s), " ")
	}
	return out
}

func sum(b []byte) []byte { h := sha256.Sum256(b); return h[:] }

func hmacSHA(key []byte, msg string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(msg))
	return m.Sum(nil)
}

// canonicalPath is the URL path encoded once, as S3 wants (slashes kept).
func canonicalPath(u *url.URL) string {
	p := u.EscapedPath()
	if p == "" {
		return "/"
	}
	return p
}

func canonicalQuery(q url.Values) string {
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		vs := append([]string(nil), q[k]...)
		sort.Strings(vs)
		for _, v := range vs {
			parts = append(parts, encode(k, true)+"="+encode(v, true))
		}
	}
	return strings.Join(parts, "&")
}

func encodePath(key string) string { return encode(key, false) }

// encode percent-encodes everything but A-Z a-z 0-9 - _ . ~ (and / unless slash).
func encode(s string, slash bool) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.' || c == '~' || (c == '/' && !slash) {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// MakeBucket creates the bucket if it does not exist (local stacks; Spaces buckets are made in the console).
func (c *S3) MakeBucket() error {
	hc := c.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	req, _ := http.NewRequest("PUT", c.Endpoint+"/"+c.Bucket, nil)
	req.Header.Set("x-amz-content-sha256", "UNSIGNED-PAYLOAD")
	Sign(req, c.AccessKey, c.SecretKey, c.Region, "s3", time.Now())
	res, err := hc.Do(req)
	if err != nil {
		return err
	}
	res.Body.Close()
	if res.StatusCode >= 300 && res.StatusCode != 409 {
		return fmt.Errorf("create bucket: %d", res.StatusCode)
	}
	return nil
}

// Put stores body (length bytes) at key.
func (c *S3) Put(key string, body io.Reader, length int64) error {
	res, err := c.do("PUT", key, nil, nil, body, length)
	if err == nil {
		res.Body.Close()
	}
	return err
}

// Get opens key; a missing key is ErrNotFound.
func (c *S3) Get(key string) (io.ReadCloser, error) {
	res, err := c.do("GET", key, nil, nil, nil, 0)
	if e, ok := err.(*s3Error); ok && e.Status == 404 {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return res.Body, nil
}

// Delete removes key; a missing key is not an error.
func (c *S3) Delete(key string) error {
	res, err := c.do("DELETE", key, nil, nil, nil, 0)
	if e, ok := err.(*s3Error); ok && e.Status == 404 {
		return nil
	}
	if err == nil {
		res.Body.Close()
	}
	return err
}

// List returns every key under prefix with its size.
func (c *S3) List(prefix string) (map[string]int64, error) {
	out := map[string]int64{}
	token := ""
	for {
		v := url.Values{"list-type": {"2"}, "prefix": {prefix}}
		if token != "" {
			v.Set("continuation-token", token)
		}
		res, err := c.do("GET", "", v, nil, nil, 0)
		if err != nil {
			return nil, err
		}
		var page struct {
			Contents []struct {
				Key  string
				Size int64
			}
			IsTruncated           bool
			NextContinuationToken string
		}
		err = xml.NewDecoder(res.Body).Decode(&page)
		res.Body.Close()
		if err != nil {
			return nil, err
		}
		for _, o := range page.Contents {
			out[o.Key] = o.Size
		}
		if !page.IsTruncated || page.NextContinuationToken == "" {
			return out, nil
		}
		token = page.NextContinuationToken
	}
}

// ErrNotFound is Get's answer for a missing key.
var ErrNotFound = errors.New("s3: not found")
