package ai

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func fakeUpstream(t *testing.T) (*httptest.Server, *[]map[string]any) {
	var seen []map[string]any
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer upstream-key" {
			w.WriteHeader(401)
			return
		}
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		seen = append(seen, body)
		switch r.URL.Path {
		case "/v1/chat/completions":
			if body["stream"] == true {
				w.Header().Set("Content-Type", "text/event-stream")
				for _, tok := range []string{"Hel", "lo"} {
					io.WriteString(w, `data: {"choices":[{"delta":{"content":"`+tok+`"}}]}`+"\n\n")
				}
				io.WriteString(w, "data: [DONE]\n\n")
				return
			}
			io.WriteString(w, `{"choices":[{"message":{"content":"Hello"}}],"usage":{"total_tokens":7}}`)
		case "/v1/embeddings":
			io.WriteString(w, `{"data":[{"embedding":[0.1,0.2,0.3]},{"embedding":[0.4,0.5,0.6]}]}`)
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(s.Close)
	return s, &seen
}

func run(h *Handler, token, payload string) (int, string) {
	r := httptest.NewRequest("POST", "/run", strings.NewReader(payload))
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Code, w.Body.String()
}

func TestAI(t *testing.T) {
	up, seen := fakeUpstream(t)
	h := &Handler{Base: up.URL, Key: "upstream-key", Models: map[string]string{"*": "gpt-local", "@cf/baai/bge-base-en-v1.5": "embed-local"},
		Resolve: func(tok string) (string, bool) { return "t", tok == "tok" }}
	// prompt and messages both become chat; the answer has Workers AI's shape
	c, b := run(h, "tok", `{"model":"@cf/meta/llama-3.1-8b-instruct","inputs":{"prompt":"hi","system":"be brief","max_tokens":5}}`)
	if c != 200 || !strings.Contains(b, `"response":"Hello"`) || !strings.Contains(b, `"total_tokens":7`) {
		t.Fatalf("chat: %d %s", c, b)
	}
	req := (*seen)[0]
	msgs := req["messages"].([]any)
	if req["model"] != "gpt-local" || req["max_tokens"] != float64(5) || len(msgs) != 2 || msgs[0].(map[string]any)["role"] != "system" {
		t.Fatalf("upstream request: %v", req)
	}
	c, b = run(h, "tok", `{"model":"m","inputs":{"messages":[{"role":"user","content":"yo"}]}}`)
	if c != 200 || (*seen)[1]["messages"].([]any)[0].(map[string]any)["content"] != "yo" {
		t.Fatalf("messages: %d %s", c, b)
	}
	// streaming: Workers AI events
	c, b = run(h, "tok", `{"model":"m","inputs":{"prompt":"hi","stream":true}}`)
	if c != 200 || !strings.Contains(b, `data: {"response":"Hel"}`) || !strings.Contains(b, `data: {"response":"lo"}`) || !strings.HasSuffix(strings.TrimSpace(b), "data: [DONE]") {
		t.Fatalf("stream: %d %q", c, b)
	}
	// embeddings
	c, b = run(h, "tok", `{"model":"@cf/baai/bge-base-en-v1.5","inputs":{"text":["a","b"]}}`)
	if c != 200 || !strings.Contains(b, `"shape":[2,3]`) || (*seen)[3]["model"] != "embed-local" {
		t.Fatalf("embeddings: %d %s", c, b)
	}
	// unsupported tasks, missing mapping, bad token
	if c, _ := run(h, "tok", `{"model":"@cf/stabilityai/stable-diffusion","inputs":{"width":512}}`); c != 501 {
		t.Fatalf("unsupported task: %d", c)
	}
	if c, _ := run(&Handler{Base: up.URL, Key: "upstream-key", Resolve: h.Resolve}, "tok", `{"model":"m","inputs":{"prompt":"x"}}`); c != 400 {
		t.Fatalf("no model mapping: %d", c)
	}
	if c, b := run(&Handler{Base: up.URL, Key: "wrong", Models: h.Models, Resolve: h.Resolve}, "tok", `{"model":"m","inputs":{"prompt":"x"}}`); c != 502 || !strings.Contains(b, "answered 401") {
		t.Fatalf("upstream error: %d %s", c, b)
	}
	if c, _ := run(h, "nope", `{}`); c != 401 {
		t.Fatalf("no token: %d", c)
	}
}

// Upstream bodies and transport errors can hold the key, the internal URL and provider
// messages: the worker gets the status and a short error type, nothing else.
func TestUpstreamErrorsDoNotLeak(t *testing.T) {
	secret := "sk-very-secret-key-123"
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(429)
		io.WriteString(w, `{"error":{"type":"rate_limit_exceeded","code":null,"message":"Incorrect API key sk-very-secret-key-123 for org-internal-42; see http://10.0.0.7/admin"}}`)
	}))
	defer bad.Close()
	h := &Handler{Base: bad.URL, Key: secret, Models: map[string]string{"*": "m"}, Resolve: func(string) (string, bool) { return "t", true }}
	c, b := run(h, "tok", `{"model":"x","inputs":{"prompt":"hi"}}`)
	if c != 502 || b != "AI upstream answered 429 (rate_limit_exceeded)\n" {
		t.Fatalf("got %d %q", c, b)
	}
	for _, leak := range []string{secret, "org-internal", "10.0.0.7", "Incorrect"} {
		if strings.Contains(b, leak) {
			t.Fatalf("response leaks %q: %s", leak, b)
		}
	}
	// an error type that is not a short token is dropped
	weird := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
		io.WriteString(w, `{"error":{"type":"internal error at http://10.0.0.7/x?key=sk-very-secret-key-123"}}`)
	}))
	defer weird.Close()
	h.Base = weird.URL
	if _, b := run(h, "tok", `{"model":"x","inputs":{"prompt":"hi"}}`); b != "AI upstream answered 500\n" {
		t.Fatalf("got %q", b)
	}
	// transport error: the URL (with credentials in it) is not repeated
	h.Base = "http://user:" + secret + "@127.0.0.1:1"
	c, b = run(h, "tok", `{"model":"x","inputs":{"prompt":"hi"}}`)
	if c != 502 || b != "AI upstream is unreachable\n" || strings.Contains(b, secret) || strings.Contains(b, "127.0.0.1") {
		t.Fatalf("transport error: %d %q", c, b)
	}
	// the log is redacted too
	if got := h.redact("Authorization: Bearer abc.def-123 and " + secret); strings.Contains(got, secret) || strings.Contains(got, "abc.def") {
		t.Fatalf("redact: %s", got)
	}
}
