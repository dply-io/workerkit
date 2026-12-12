package r2

import (
	"bytes"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/dply-io/workerkit/meter"
)

// Handler serves the protocol workerd's r2Bucket binding sends to its service:
// GET / with a cf-r2-request header (head, get, list) and PUT / whose body is a JSON
// request of cf-r2-metadata-size bytes followed by the value (put, delete, multipart).
// Objects are stored in S3 at "<tenant>/<bucket>/<key>"; X-Bucket (injected by workerd)
// names the bucket. Custom and HTTP metadata ride in one x-amz-meta header.
type Handler struct {
	S3      *S3
	Resolve func(token string) (tenant string, ok bool)
}

const (
	hdrReq  = "cf-r2-request"
	hdrSize = "cf-r2-metadata-size"
	hdrErr  = "cf-r2-error"
	metaHdr = "x-amz-meta-dply"
)

type r2Err struct {
	status int
	code   int
	msg    string
	obj    *props // sent as the body (412 on a failed condition)
}

func (e *r2Err) Error() string { return e.msg }

func errNoSuchKey() *r2Err { return &r2Err{404, 10007, "The specified key does not exist.", nil} }
func errInternal(err error) *r2Err {
	return &r2Err{500, 10001, "We encountered an internal error. Please try again. (" + err.Error() + ")", nil}
}

type field struct {
	K string `json:"k"`
	V string `json:"v"`
}

type httpFields struct {
	ContentType        string `json:"contentType,omitempty"`
	ContentLanguage    string `json:"contentLanguage,omitempty"`
	ContentDisposition string `json:"contentDisposition,omitempty"`
	ContentEncoding    string `json:"contentEncoding,omitempty"`
	CacheControl       string `json:"cacheControl,omitempty"`
	CacheExpiry        *int64 `json:"cacheExpiry,omitempty"`
}

// props is an R2 object as workerd wants it.
type props struct {
	Name         string            `json:"name"`
	Version      string            `json:"version"`
	Size         int64             `json:"size"`
	Etag         string            `json:"etag"`
	Uploaded     int64             `json:"uploaded"`
	HTTPFields   httpFields        `json:"httpFields"`
	CustomFields []field           `json:"customFields"`
	Range        *rng              `json:"range,omitempty"`
	Checksums    map[string]string `json:"checksums"`
}

type rng struct {
	Offset int64 `json:"offset"`
	Length int64 `json:"length"`
}

// stored is what we keep in the x-amz-meta header.
type stored struct {
	V string            `json:"v"`
	U int64             `json:"u"`
	H httpFields        `json:"h"`
	C []field           `json:"c"`
	K map[string]string `json:"k,omitempty"` // checksums other than md5
}

type etagCond struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

// num reads a JSON number or numeric string.
type num int64

func (n *num) UnmarshalJSON(b []byte) error {
	v, err := strconv.ParseFloat(strings.Trim(string(b), `"`), 64)
	*n = num(v)
	return err
}

type cond struct {
	EtagMatches      []etagCond `json:"etagMatches"`
	EtagDoesNotMatch []etagCond `json:"etagDoesNotMatch"`
	UploadedBefore   *num       `json:"uploadedBefore"`
	UploadedAfter    *num       `json:"uploadedAfter"`
	SecondsGran      bool       `json:"secondsGranularity"`
}

type request struct {
	Method      string                                 `json:"method"`
	Object      string                                 `json:"object"`
	Range       *struct{ Offset, Length, Suffix *num } `json:"range"`
	RangeHeader string                                 `json:"rangeHeader"`
	OnlyIf      *cond                                  `json:"onlyIf"`
	CustomField []field                                `json:"customFields"`
	HTTPFields  httpFields                             `json:"httpFields"`
	MD5         string                                 `json:"md5"` // base64
	SHA1        string                                 `json:"sha1"`
	SHA256      string                                 `json:"sha256"`
	SHA384      string                                 `json:"sha384"`
	SHA512      string                                 `json:"sha512"`
	UploadID    string                                 `json:"uploadId"`
	PartNumber  int                                    `json:"partNumber"`
	Parts       []struct {
		Etag string `json:"etag"`
		Part int    `json:"part"`
	} `json:"parts"`
	Limit      *int   `json:"limit"`
	Prefix     string `json:"prefix"`
	Cursor     string `json:"cursor"`
	Delimiter  string `json:"delimiter"`
	StartAfter string `json:"startAfter"`
	Include    []int  `json:"include"`
}

func (h Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	tenant, ok := h.Resolve(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	bucket := r.Header.Get("X-Bucket")
	if !ok || bucket == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if dotSegment(bucket) {
		http.Error(w, "bad bucket name", http.StatusBadRequest)
		return
	}
	base := tenant + "/" + bucket + "/"
	err := h.serve(w, r, base)
	var e *r2Err
	if err != nil && !errors.As(err, &e) {
		e = errInternal(err)
	}
	if e != nil {
		writeErr(w, e)
	}
}

func writeErr(w http.ResponseWriter, e *r2Err) {
	eh, _ := json.Marshal(map[string]any{"message": e.msg, "version": 1, "v4code": e.code})
	w.Header().Set(hdrErr, string(eh))
	if e.obj != nil {
		b, _ := json.Marshal(e.obj)
		w.Header().Set(hdrSize, strconv.Itoa(len(b)))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(e.status)
		w.Write(b)
		return
	}
	w.WriteHeader(e.status)
}

func (h Handler) serve(w http.ResponseWriter, r *http.Request, base string) error {
	switch r.Method {
	case "GET":
		var q request
		raw := r.Header.Get(hdrReq)
		if raw == "" || json.Unmarshal([]byte(raw), &q) != nil {
			return &r2Err{400, 10029, "Metadata missing or invalid", nil}
		}
		switch q.Method {
		case "head":
			meter.Add(r, "r2.class_b", 1)
			p, err := h.head(base, q.Object)
			if err != nil {
				return err
			}
			p.Range = &rng{0, p.Size}
			return writeProps(w, p, nil, 0)
		case "get":
			meter.Add(r, "r2.class_b", 1)
			return h.get(w, base, q)
		case "list":
			meter.Add(r, "r2.class_a", 1)
			return h.list(w, base, q)
		}
	case "PUT":
		size, err := strconv.Atoi(r.Header.Get(hdrSize))
		if err != nil || size < 0 || r.ContentLength < int64(size) {
			return &r2Err{400, 10029, "Metadata missing or invalid", nil}
		}
		mb := make([]byte, size)
		if _, err := io.ReadFull(r.Body, mb); err != nil {
			return &r2Err{400, 10029, "Metadata missing or invalid", nil}
		}
		var q request
		var del struct {
			Object  string   `json:"object"`
			Objects []string `json:"objects"`
		}
		if json.Unmarshal(mb, &q) != nil || json.Unmarshal(mb, &del) != nil {
			return &r2Err{400, 10029, "Metadata missing or invalid", nil}
		}
		vsize := r.ContentLength - int64(size)
		if q.Method != "delete" && q.Method != "abortMultipartUpload" { // deletes and aborts are free
			meter.Add(r, "r2.class_a", 1)
		}
		switch q.Method {
		case "put":
			return h.put(w, base, q, r.Body, vsize)
		case "delete":
			keys := del.Objects
			if del.Object != "" {
				keys = []string{del.Object}
			}
			for _, k := range keys {
				if err := checkKey(k); err != nil {
					return err
				}
			}
			for _, k := range keys {
				if _, err := h.S3.do("DELETE", base+k, nil, nil, nil, 0); err != nil && !isStatus(err, 404) {
					return errInternal(err)
				}
			}
			return nil
		case "createMultipartUpload":
			return h.createMultipart(w, base, q)
		case "uploadPart":
			return h.uploadPart(w, base, q, r.Body, vsize)
		case "completeMultipartUpload":
			return h.completeMultipart(w, base, q)
		case "abortMultipartUpload":
			if err := checkKey(q.Object); err != nil {
				return err
			}
			_, err := h.S3.do("DELETE", base+q.Object, url.Values{"uploadId": {q.UploadID}}, nil, nil, 0)
			return mapS3(err)
		}
	}
	return &r2Err{500, 10001, "We encountered an internal error. Please try again.", nil}
}

// dotSegment reports whether s has a "." or ".." path segment: an S3 store or proxy that
// normalises the URL path would resolve it out of "<tenant>/<bucket>/" into another tenant's objects.
func dotSegment(s string) bool {
	for _, seg := range strings.Split(s, "/") {
		if seg == "." || seg == ".." {
			return true
		}
	}
	return false
}

func checkKey(k string) error {
	if k == "" || len(k) > 1024 || dotSegment(k) {
		return &r2Err{400, 10020, "The specified object name is not valid.", nil}
	}
	return nil
}

func isStatus(err error, code int) bool {
	var e *s3Error
	return errors.As(err, &e) && e.Status == code
}

// mapS3 turns an S3 error into the R2 error workerd expects.
func mapS3(err error) error {
	var e *s3Error
	if err == nil || !errors.As(err, &e) {
		return err
	}
	switch e.Code {
	case "NoSuchUpload":
		return &r2Err{400, 10024, "The specified multipart upload does not exist.", nil}
	case "InvalidPart", "InvalidPartOrder":
		return &r2Err{400, 10025, "One or more of the specified parts could not be found.", nil}
	case "EntityTooSmall":
		return &r2Err{400, 10011, "Your proposed upload is smaller than the minimum allowed object size.", nil}
	case "BadDigest", "InvalidDigest":
		return &r2Err{400, 10037, "The checksum you specified did not match what we received.", nil}
	}
	if e.Status == 404 {
		return errNoSuchKey()
	}
	return errInternal(err)
}

// propsFrom builds an object from S3 response headers.
func propsFrom(key string, hd http.Header, size int64) *props {
	p := &props{Name: key, Size: size, Etag: strings.Trim(hd.Get("Etag"), `"`), CustomFields: []field{}, Checksums: map[string]string{}}
	var s stored
	if raw, err := base64.StdEncoding.DecodeString(hd.Get(metaHdr)); err == nil && json.Unmarshal(raw, &s) == nil {
		p.Version, p.Uploaded, p.HTTPFields = s.V, s.U, s.H
		if s.C != nil {
			p.CustomFields = s.C
		}
		for k, v := range s.K {
			p.Checksums[k] = v
		}
	} else { // object not written through R2
		p.Version = p.Etag
		if t, err := http.ParseTime(hd.Get("Last-Modified")); err == nil {
			p.Uploaded = t.UnixMilli()
		}
		p.HTTPFields.ContentType = hd.Get("Content-Type")
	}
	if len(p.Etag) == 32 {
		p.Checksums["0"] = p.Etag
	}
	return p
}

func (h Handler) head(base, key string) (*props, error) {
	if err := checkKey(key); err != nil {
		return nil, err
	}
	res, err := h.S3.do("HEAD", base+key, nil, nil, nil, 0)
	if err != nil {
		return nil, mapS3(err)
	}
	res.Body.Close()
	return propsFrom(key, res.Header, res.ContentLength), nil
}

// writeProps sends metadata JSON followed by the value (nil value = metadata only).
func writeProps(w http.ResponseWriter, p *props, value io.Reader, vlen int64) error {
	mb, _ := json.Marshal(p)
	w.Header().Set(hdrSize, strconv.Itoa(len(mb)))
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Length", strconv.FormatInt(int64(len(mb))+vlen, 10))
	w.Write(mb)
	if value != nil {
		io.Copy(w, value)
	}
	return nil
}

func (c *cond) test(p *props) bool {
	if p == nil {
		return c.EtagMatches == nil && c.UploadedAfter == nil
	}
	includes := func(l []etagCond, weak bool) bool {
		for _, e := range l {
			if e.Type == "wildcard" || e.Value == p.Etag && (e.Type == "strong" || weak) {
				return true
			}
		}
		return false
	}
	trunc := func(ms int64) int64 {
		if c.SecondsGran {
			return ms / 1000 * 1000
		}
		return ms
	}
	ifMatch := c.EtagMatches == nil || includes(c.EtagMatches, false)
	ifNone := c.EtagDoesNotMatch == nil || !includes(c.EtagDoesNotMatch, true)
	last := trunc(p.Uploaded)
	ifMod := c.UploadedAfter == nil || trunc(int64(*c.UploadedAfter)) < last || c.EtagDoesNotMatch != nil && ifNone
	ifUnmod := c.UploadedBefore == nil || last < trunc(int64(*c.UploadedBefore)) || c.EtagMatches != nil && ifMatch
	return ifMatch && ifNone && ifMod && ifUnmod
}

func (h Handler) get(w http.ResponseWriter, base string, q request) error {
	p, err := h.head(base, q.Object)
	if err != nil {
		return err
	}
	if q.OnlyIf != nil && !q.OnlyIf.test(p) {
		p.Range = &rng{0, p.Size}
		return &r2Err{412, 10031, "At least one of the pre-conditions you specified did not hold.", p}
	}
	hdr := http.Header{}
	p.Range = &rng{0, p.Size}
	switch {
	case q.RangeHeader != "":
		hdr.Set("Range", q.RangeHeader)
		start, end, ok := parseRange(q.RangeHeader, p.Size)
		if !ok {
			return &r2Err{416, 10039, "The requested range is not satisfiable", nil}
		}
		p.Range = &rng{start, end - start + 1}
	case q.Range != nil:
		off, length := int64(0), p.Size
		if q.Range.Suffix != nil {
			s := int64(*q.Range.Suffix)
			if s <= 0 {
				return &r2Err{416, 10039, "The requested range is not satisfiable", nil}
			}
			s = min(s, p.Size)
			off, length = p.Size-s, s
		} else {
			if q.Range.Offset != nil {
				off = int64(*q.Range.Offset)
			}
			length = p.Size - off
			if q.Range.Length != nil {
				length = int64(*q.Range.Length)
			}
			if off < 0 || off > p.Size || length <= 0 {
				return &r2Err{416, 10039, "The requested range is not satisfiable", nil}
			}
			length = min(length, p.Size-off)
		}
		p.Range = &rng{off, length}
		hdr.Set("Range", fmt.Sprintf("bytes=%d-%d", off, off+length-1))
	}
	if p.Size == 0 {
		return writeProps(w, p, bytes.NewReader(nil), 0)
	}
	res, err := h.S3.do("GET", base+q.Object, nil, hdr, nil, 0)
	if err != nil {
		return mapS3(err)
	}
	defer res.Body.Close()
	return writeProps(w, p, res.Body, p.Range.Length)
}

// parseRange handles one "bytes=a-b", "bytes=a-" or "bytes=-n" range.
func parseRange(h string, size int64) (start, end int64, ok bool) {
	s, found := strings.CutPrefix(h, "bytes=")
	if !found || strings.Contains(s, ",") {
		return 0, 0, false
	}
	a, b, _ := strings.Cut(s, "-")
	switch {
	case a == "":
		n, err := strconv.ParseInt(b, 10, 64)
		if err != nil || n <= 0 {
			return 0, 0, false
		}
		n = min(n, size)
		return size - n, size - 1, size > 0
	default:
		st, err := strconv.ParseInt(a, 10, 64)
		if err != nil || st >= size {
			return 0, 0, false
		}
		en := size - 1
		if b != "" {
			if en, err = strconv.ParseInt(b, 10, 64); err != nil || en < st {
				return 0, 0, false
			}
			en = min(en, size-1)
		}
		return st, en, true
	}
}

func (q *request) metaHeaders() http.Header {
	s := stored{V: randHex(16), U: time.Now().UnixMilli(), H: q.HTTPFields, C: q.CustomField}
	hd := http.Header{}
	b, _ := json.Marshal(s)
	hd.Set(metaHdr, base64.StdEncoding.EncodeToString(b))
	if q.HTTPFields.ContentType != "" {
		hd.Set("Content-Type", q.HTTPFields.ContentType)
	}
	return hd
}

func metaSize(c []field) int {
	n := 0
	for _, f := range c {
		n += len(f.K) + len(f.V)
	}
	return n
}

func (h Handler) put(w http.ResponseWriter, base string, q request, body io.Reader, size int64) error {
	if err := checkKey(q.Object); err != nil {
		return err
	}
	if metaSize(q.CustomField) > 2048 {
		return &r2Err{400, 10012, "Your metadata headers exceed the maximum allowed metadata size.", nil}
	}
	if q.OnlyIf != nil {
		old, err := h.head(base, q.Object)
		if err != nil && !isNoSuchKey(err) {
			return err
		}
		if !q.OnlyIf.test(old) {
			return &r2Err{412, 10031, "At least one of the pre-conditions you specified did not hold.", nil}
		}
	}
	// Hash while uploading; the extra checksums are verified afterwards (S3 checks MD5 itself).
	hashes := map[string]hash.Hash{}
	want := map[string]string{}
	for name, f := range map[string]struct {
		h   func() hash.Hash
		hex string
	}{"2": {sha256.New, q.SHA256}, "1": {sha1.New, q.SHA1}, "3": {sha512.New384, q.SHA384}, "4": {sha512.New, q.SHA512}} {
		if f.hex != "" {
			hashes[name], want[name] = f.h(), strings.ToLower(f.hex)
		}
	}
	var ws []io.Writer
	for _, hh := range hashes {
		ws = append(ws, hh)
	}
	hd := q.metaHeaders()
	if q.MD5 != "" {
		hd.Set("Content-MD5", q.MD5)
	}
	var src io.Reader = body
	if len(ws) > 0 {
		src = io.TeeReader(body, io.MultiWriter(ws...))
	}
	res, err := h.S3.do("PUT", base+q.Object, nil, hd, io.LimitReader(src, size), size)
	if err != nil {
		return mapS3(err)
	}
	res.Body.Close()
	for name, hh := range hashes {
		if hex.EncodeToString(hh.Sum(nil)) != want[name] {
			h.S3.do("DELETE", base+q.Object, nil, nil, nil, 0)
			return &r2Err{400, 10037, "The checksum you specified did not match what we received.", nil}
		}
	}
	p, err := h.head(base, q.Object)
	if err != nil {
		return err
	}
	return writeProps(w, p, nil, 0)
}

func isNoSuchKey(err error) bool {
	var e *r2Err
	return errors.As(err, &e) && e.code == 10007
}

func (h Handler) list(w http.ResponseWriter, base string, q request) error {
	limit := 1000
	if q.Limit != nil {
		limit = *q.Limit
	}
	if limit < 1 || limit > 1000 {
		return &r2Err{400, 10022, "MaxKeys params must be positive integer <= 1000.", nil}
	}
	include := len(q.Include) > 0
	if include {
		limit = min(limit, 100)
	}
	startAfter := q.StartAfter
	if q.Cursor != "" {
		if b, err := base64.StdEncoding.DecodeString(q.Cursor); err == nil && string(b) > startAfter {
			startAfter = string(b)
		}
	}
	v := url.Values{"list-type": {"2"}, "prefix": {base + q.Prefix}, "max-keys": {strconv.Itoa(limit + 1)}}
	if q.Delimiter != "" {
		v.Set("delimiter", q.Delimiter)
	}
	if startAfter != "" {
		v.Set("start-after", base+startAfter)
	}
	res, err := h.S3.do("GET", "", v, nil, nil, 0)
	if err != nil {
		return mapS3(err)
	}
	defer res.Body.Close()
	var out struct {
		Contents []struct {
			Key          string
			Size         int64
			ETag         string
			LastModified time.Time
		}
		CommonPrefixes []struct{ Prefix string }
	}
	if err := xml.NewDecoder(res.Body).Decode(&out); err != nil {
		return errInternal(err)
	}
	type entry struct {
		key    string
		prefix bool
		i      int
	}
	var entries []entry
	for i, c := range out.Contents {
		entries = append(entries, entry{strings.TrimPrefix(c.Key, base), false, i})
	}
	for i, c := range out.CommonPrefixes {
		entries = append(entries, entry{strings.TrimPrefix(c.Prefix, base), true, i})
	}
	// objects and prefixes merge in key order, as one page
	for i := 1; i < len(entries); i++ {
		for j := i; j > 0 && entries[j].key < entries[j-1].key; j-- {
			entries[j], entries[j-1] = entries[j-1], entries[j]
		}
	}
	truncated := len(entries) > limit
	if truncated {
		entries = entries[:limit]
	}
	objects := []*props{}
	prefixes := []string{}
	last := ""
	for _, e := range entries {
		last = e.key
		if e.prefix {
			prefixes = append(prefixes, e.key)
			continue
		}
		c := out.Contents[e.i]
		var p *props
		if include {
			if p, err = h.head(base, e.key); err != nil {
				return err
			}
		} else {
			p = &props{Name: e.key, Version: strings.Trim(c.ETag, `"`), Size: c.Size, Etag: strings.Trim(c.ETag, `"`), Uploaded: c.LastModified.UnixMilli(), CustomFields: []field{}, Checksums: map[string]string{}}
		}
		objects = append(objects, p)
	}
	resp := map[string]any{"objects": objects, "truncated": truncated, "delimitedPrefixes": prefixes}
	if truncated {
		resp["cursor"] = base64.StdEncoding.EncodeToString([]byte(last))
	}
	b, _ := json.Marshal(resp)
	w.Header().Set(hdrSize, strconv.Itoa(len(b)))
	w.Header().Set("Content-Type", "application/json")
	w.Write(b)
	return nil
}

func (h Handler) createMultipart(w http.ResponseWriter, base string, q request) error {
	if err := checkKey(q.Object); err != nil {
		return err
	}
	res, err := h.S3.do("POST", base+q.Object, url.Values{"uploads": {""}}, q.metaHeaders(), nil, 0)
	if err != nil {
		return mapS3(err)
	}
	defer res.Body.Close()
	var x struct{ UploadId string }
	if err := xml.NewDecoder(res.Body).Decode(&x); err != nil {
		return errInternal(err)
	}
	return writeJSON(w, map[string]string{"uploadId": x.UploadId})
}

func (h Handler) uploadPart(w http.ResponseWriter, base string, q request, body io.Reader, size int64) error {
	if err := checkKey(q.Object); err != nil {
		return err
	}
	v := url.Values{"partNumber": {strconv.Itoa(q.PartNumber)}, "uploadId": {q.UploadID}}
	res, err := h.S3.do("PUT", base+q.Object, v, nil, io.LimitReader(body, size), size)
	if err != nil {
		return mapS3(err)
	}
	res.Body.Close()
	return writeJSON(w, map[string]string{"etag": strings.Trim(res.Header.Get("Etag"), `"`)})
}

func (h Handler) completeMultipart(w http.ResponseWriter, base string, q request) error {
	if err := checkKey(q.Object); err != nil {
		return err
	}
	var b bytes.Buffer
	b.WriteString("<CompleteMultipartUpload>")
	for _, p := range q.Parts {
		fmt.Fprintf(&b, "<Part><PartNumber>%d</PartNumber><ETag>%s</ETag></Part>", p.Part, p.Etag)
	}
	b.WriteString("</CompleteMultipartUpload>")
	res, err := h.S3.do("POST", base+q.Object, url.Values{"uploadId": {q.UploadID}}, nil, bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		return mapS3(err)
	}
	// S3 can answer 200 with an error body
	rb, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if bytes.Contains(rb, []byte("<Error>")) {
		var x struct{ Code string }
		xml.Unmarshal(rb, &x)
		return mapS3(&s3Error{Status: 400, Code: x.Code})
	}
	p, err := h.head(base, q.Object)
	if err != nil {
		return err
	}
	return writeProps(w, p, nil, 0)
}

func writeJSON(w http.ResponseWriter, v any) error {
	b, _ := json.Marshal(v)
	w.Header().Set(hdrSize, strconv.Itoa(len(b)))
	w.Header().Set("Content-Type", "application/json")
	w.Write(b)
	return nil
}

func randHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}
