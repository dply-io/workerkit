package kv

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Handler serves the KV protocol workerd's kvNamespace binding sends:
//
//	GET /<key>  PUT /<key>  DELETE /<key>  GET /?prefix&cursor&key_count_limit  POST /bulk/get
//
// Resolve maps the bearer token workerd injects to a tenant; the X-Namespace header
// (injected too) names the namespace. Keys live under "<tenant>/<namespace>".
type Handler struct {
	Store   Store
	Resolve func(token string) (tenant string, ok bool)
}

const (
	maxKey   = 512
	maxValue = 25 << 20
	maxMeta  = 1024
)

func (h Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	tenant, ok := h.Resolve(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	nsID := r.Header.Get("X-Namespace")
	if !ok || nsID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	ns := tenant + "/" + nsID
	q := r.URL.Query()
	path := r.URL.EscapedPath()
	switch {
	case r.Method == "POST" && path == "/bulk/get":
		h.bulk(w, r, ns)
	case r.Method == "GET" && path == "/":
		h.list(w, ns, q)
	case path == "/" || path == "":
		http.Error(w, "missing key", http.StatusBadRequest)
	default:
		key := path[1:]
		if strings.EqualFold(q.Get("urlencoded"), "true") {
			var err error
			if key, err = url.PathUnescape(key); err != nil {
				http.Error(w, "Could not URL-decode key name", http.StatusBadRequest)
				return
			}
		}
		if msg := badKey(key); msg != "" {
			http.Error(w, msg, http.StatusBadRequest)
			return
		}
		switch r.Method {
		case "GET":
			h.get(w, ns, key)
		case "PUT":
			h.put(w, r, ns, key, q)
		case "DELETE":
			fail(w, h.Store.Delete(ns, key))
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}
}

func badKey(k string) string {
	switch {
	case k == "":
		return "Key names must not be empty"
	case k == "." || k == "..":
		return `Illegal key name "` + k + `". Please use a different name.`
	case len(k) > maxKey:
		return "UTF-8 encoded length of " + strconv.Itoa(len(k)) + " exceeds key length limit of 512."
	}
	return ""
}

func fail(w http.ResponseWriter, err error) {
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (h Handler) get(w http.ResponseWriter, ns, key string) {
	e, err := h.Store.Get(ns, key)
	if err != nil {
		fail(w, err)
		return
	}
	if e == nil {
		http.Error(w, "Not Found", http.StatusNotFound)
		return
	}
	if e.Expiration != 0 {
		w.Header().Set("CF-Expiration", strconv.FormatInt(e.Expiration, 10))
	}
	if len(e.Metadata) > 0 {
		w.Header().Set("CF-KV-Metadata", string(e.Metadata))
	}
	w.Write(e.Value)
}

func (h Handler) put(w http.ResponseWriter, r *http.Request, ns, key string, q url.Values) {
	now := time.Now().Unix()
	var exp int64
	if s := q.Get("expiration_ttl"); s != "" {
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil || n <= 0 {
			http.Error(w, "Invalid expiration_ttl of "+s+". Please specify integer greater than 0.", http.StatusBadRequest)
			return
		}
		if n < 60 {
			http.Error(w, "Invalid expiration_ttl of "+s+". Expiration TTL must be at least 60.", http.StatusBadRequest)
			return
		}
		exp = now + n
	} else if s := q.Get("expiration"); s != "" {
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil || n <= now {
			http.Error(w, "Invalid expiration of "+s+". Please specify integer greater than the current number of seconds since the UNIX epoch.", http.StatusBadRequest)
			return
		}
		if n < now+60 {
			http.Error(w, "Invalid expiration of "+s+". Expiration times must be at least 60 seconds in the future.", http.StatusBadRequest)
			return
		}
		exp = n
	}
	var meta json.RawMessage
	if m := r.Header.Get("CF-KV-Metadata"); m != "" {
		if len(m) > maxMeta {
			http.Error(w, "Metadata length of "+strconv.Itoa(len(m))+" exceeds limit of 1024.", http.StatusRequestEntityTooLarge)
			return
		}
		if !json.Valid([]byte(m)) {
			http.Error(w, "metadata is not JSON", http.StatusBadRequest)
			return
		}
		meta = json.RawMessage(m)
	}
	v, err := io.ReadAll(io.LimitReader(r.Body, maxValue+1))
	if err != nil {
		fail(w, err)
		return
	}
	if len(v) > maxValue {
		http.Error(w, "Value length exceeds limit of 26214400.", http.StatusRequestEntityTooLarge)
		return
	}
	fail(w, h.Store.Put(ns, key, Entry{Value: v, Metadata: meta, Expiration: exp}))
}

func (h Handler) list(w http.ResponseWriter, ns string, q url.Values) {
	limit := 1000
	if s := q.Get("key_count_limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > 1000 {
			http.Error(w, "Invalid key_count_limit of "+s+". Please specify an integer between 1 and 1000.", http.StatusBadRequest)
			return
		}
		limit = n
	}
	keys, next, err := h.Store.List(ns, q.Get("prefix"), q.Get("cursor"), limit)
	if err != nil {
		fail(w, err)
		return
	}
	type jk struct {
		Name       string  `json:"name"`
		Expiration int64   `json:"expiration,omitempty"`
		Metadata   *string `json:"metadata,omitempty"` // workerd wants metadata as a JSON string
	}
	out := struct {
		Keys         []jk    `json:"keys"`
		ListComplete bool    `json:"list_complete"`
		Cursor       *string `json:"cursor,omitempty"`
		CacheStatus  *string `json:"cacheStatus"`
	}{Keys: []jk{}, ListComplete: next == ""}
	for _, k := range keys {
		j := jk{Name: k.Name, Expiration: k.Expiration}
		if len(k.Metadata) > 0 {
			m := string(k.Metadata)
			j.Metadata = &m
		}
		out.Keys = append(out.Keys, j)
	}
	if next != "" {
		out.Cursor = &next
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(out)
}

func (h Handler) bulk(w http.ResponseWriter, r *http.Request, ns string) {
	var req struct {
		Keys         []string `json:"keys"`
		Type         string   `json:"type"`
		WithMetadata bool     `json:"withMetadata"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if req.Type != "" && req.Type != "text" && req.Type != "json" {
		http.Error(w, `"`+req.Type+`" is not a valid type. Use "json" or "text"`, http.StatusBadRequest)
		return
	}
	if len(req.Keys) < 1 || len(req.Keys) > 100 {
		http.Error(w, "You must request between 1 and 100 keys", http.StatusBadRequest)
		return
	}
	out := map[string]any{}
	for _, k := range req.Keys {
		if msg := badKey(k); msg != "" {
			http.Error(w, msg, http.StatusBadRequest)
			return
		}
		e, err := h.Store.Get(ns, k)
		if err != nil {
			fail(w, err)
			return
		}
		if e == nil {
			out[k] = nil
			continue
		}
		var val any = string(e.Value)
		if req.Type == "json" {
			if err := json.Unmarshal(e.Value, &val); err != nil {
				http.Error(w, "At least one of the requested keys corresponds to a non-json value", http.StatusBadRequest)
				return
			}
		}
		if req.WithMetadata {
			var meta any
			if len(e.Metadata) > 0 {
				json.Unmarshal(e.Metadata, &meta)
			}
			val = map[string]any{"value": val, "metadata": meta}
		}
		out[k] = val
	}
	json.NewEncoder(w).Encode(out)
}
