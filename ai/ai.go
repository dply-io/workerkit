// Package ai implements the Workers AI binding on any OpenAI-compatible endpoint: text
// generation (/v1/chat/completions, with streaming) and embeddings (/v1/embeddings). The
// upstream URL, key and model names are the operator's; workers never see them.
package ai

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
)

// Handler serves POST /run {model, inputs, options} for the binding stub.
type Handler struct {
	Base      string            // e.g. https://api.openai.com or http://vllm:8000 (without /v1)
	Key       string            // bearer key for the upstream, never given to workers
	Models    map[string]string // Workers AI model id -> upstream model; "*" is the fallback
	Embedding string            // upstream model for embedding tasks when Models has no entry
	Client    *http.Client
	Resolve   func(token string) (tenant string, ok bool)
}

// FromEnv reads AI_BASE_URL, AI_API_KEY, AI_MODEL_MAP (JSON object, "*" = default model) and
// AI_EMBEDDING_MODEL. It returns nil when AI_BASE_URL is unset.
func FromEnv(resolve func(string) (string, bool)) *Handler {
	base := os.Getenv("AI_BASE_URL")
	if base == "" {
		return nil
	}
	h := &Handler{Base: strings.TrimRight(base, "/"), Key: os.Getenv("AI_API_KEY"), Embedding: os.Getenv("AI_EMBEDDING_MODEL"), Resolve: resolve, Models: map[string]string{}}
	if m := os.Getenv("AI_MODEL_MAP"); m != "" {
		json.Unmarshal([]byte(m), &h.Models)
	}
	return h
}

func fail(w http.ResponseWriter, code int, msg string) {
	http.Error(w, msg, code)
}

func (h *Handler) model(id string, embedding bool) (string, bool) {
	if m, ok := h.Models[id]; ok {
		return m, true
	}
	if embedding && h.Embedding != "" {
		return h.Embedding, true
	}
	if m, ok := h.Models["*"]; ok && !embedding {
		return m, true
	}
	return "", false
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.Resolve(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")); !ok || r.Method != "POST" {
		fail(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var req struct {
		Model   string         `json:"model"`
		Inputs  map[string]any `json:"inputs"`
		Options map[string]any `json:"options"`
	}
	if json.NewDecoder(io.LimitReader(r.Body, 16<<20)).Decode(&req) != nil || req.Model == "" || req.Inputs == nil {
		fail(w, http.StatusBadRequest, "need {model, inputs}")
		return
	}
	switch {
	case req.Inputs["text"] != nil && req.Inputs["prompt"] == nil && req.Inputs["messages"] == nil:
		h.embed(w, req.Model, req.Inputs)
	case req.Inputs["prompt"] != nil || req.Inputs["messages"] != nil:
		h.chat(w, req.Model, req.Inputs)
	default:
		fail(w, http.StatusNotImplemented, "this Workers AI task is not supported on dply base: only text generation (prompt or messages) and embeddings (text) are")
	}
}

func (h *Handler) post(path string, body any) (*http.Response, error) {
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", h.Base+path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	if h.Key != "" {
		req.Header.Set("Authorization", "Bearer "+h.Key)
	}
	c := h.Client
	if c == nil {
		c = &http.Client{Timeout: 10 * time.Minute}
	}
	return c.Do(req)
}

var token = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,40}$`)

// redact removes the upstream key and any bearer token from text bound for the log.
func (h *Handler) redact(s string) string {
	if h.Key != "" {
		s = strings.ReplaceAll(s, h.Key, "[redacted]")
	}
	return bearer.ReplaceAllString(s, "Bearer [redacted]")
}

var bearer = regexp.MustCompile(`(?i)bearer\s+[A-Za-z0-9._~+/=-]+`)

// upstreamErr tells the worker only that the upstream failed, with its status code and, when
// it is a short token, the error type or code (rate_limit_exceeded, model_not_found). The
// upstream's own message, URL and body stay in the host's log, redacted.
func (h *Handler) upstreamErr(w http.ResponseWriter, res *http.Response) {
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<14))
	log.Printf("ai: upstream answered %d: %.500s", res.StatusCode, h.redact(string(b)))
	msg := fmt.Sprintf("AI upstream answered %d", res.StatusCode)
	var e struct {
		Error struct {
			Type any `json:"type"`
			Code any `json:"code"`
		} `json:"error"`
	}
	if json.Unmarshal(b, &e) == nil {
		for _, v := range []any{e.Error.Code, e.Error.Type} {
			if s, ok := v.(string); ok && token.MatchString(s) {
				msg += " (" + s + ")"
				break
			}
		}
	}
	fail(w, http.StatusBadGateway, msg)
}

// unreachable logs a transport error (which can carry the URL) and gives the worker nothing but the fact.
func (h *Handler) unreachable(w http.ResponseWriter, err error) {
	log.Printf("ai: upstream request failed: %s", h.redact(err.Error()))
	fail(w, http.StatusBadGateway, "AI upstream is unreachable")
}

func (h *Handler) chat(w http.ResponseWriter, model string, in map[string]any) {
	up, ok := h.model(model, false)
	if !ok {
		fail(w, http.StatusBadRequest, "no upstream model configured for "+model+" (set AI_MODEL_MAP)")
		return
	}
	body := map[string]any{"model": up}
	if m, ok := in["messages"]; ok {
		body["messages"] = m
	} else {
		msgs := []map[string]any{}
		if s, ok := in["system"].(string); ok {
			msgs = append(msgs, map[string]any{"role": "system", "content": s})
		}
		msgs = append(msgs, map[string]any{"role": "user", "content": in["prompt"]})
		body["messages"] = msgs
	}
	for from, to := range map[string]string{"max_tokens": "max_tokens", "temperature": "temperature", "top_p": "top_p", "seed": "seed", "tools": "tools", "response_format": "response_format", "stop": "stop", "frequency_penalty": "frequency_penalty", "presence_penalty": "presence_penalty"} {
		if v, ok := in[from]; ok {
			body[to] = v
		}
	}
	stream, _ := in["stream"].(bool)
	if stream {
		body["stream"] = true
	}
	res, err := h.post("/v1/chat/completions", body)
	if err != nil {
		h.unreachable(w, err)
		return
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		h.upstreamErr(w, res)
		return
	}
	if !stream {
		var out struct {
			Choices []struct {
				Message struct {
					Content   string `json:"content"`
					ToolCalls []any  `json:"tool_calls"`
				} `json:"message"`
			} `json:"choices"`
			Usage map[string]any `json:"usage"`
		}
		if json.NewDecoder(res.Body).Decode(&out) != nil || len(out.Choices) == 0 {
			fail(w, http.StatusBadGateway, "AI upstream sent an unreadable answer")
			return
		}
		resp := map[string]any{"response": out.Choices[0].Message.Content, "usage": out.Usage}
		if len(out.Choices[0].Message.ToolCalls) > 0 {
			resp["tool_calls"] = out.Choices[0].Message.ToolCalls
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
		return
	}
	// Streaming: turn each OpenAI delta into Workers AI's {"response": "..."} event.
	w.Header().Set("Content-Type", "text/event-stream")
	fl, _ := w.(http.Flusher)
	sc := bufio.NewScanner(res.Body)
	sc.Buffer(make([]byte, 1<<16), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		data, ok := strings.CutPrefix(line, "data:")
		if !ok {
			continue
		}
		data = strings.TrimSpace(data)
		if data == "[DONE]" {
			break
		}
		var ch struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
			} `json:"choices"`
			Usage map[string]any `json:"usage"`
		}
		if json.Unmarshal([]byte(data), &ch) != nil {
			continue
		}
		if len(ch.Choices) > 0 && ch.Choices[0].Delta.Content != "" {
			b, _ := json.Marshal(map[string]any{"response": ch.Choices[0].Delta.Content})
			fmt.Fprintf(w, "data: %s\n\n", b)
			if fl != nil {
				fl.Flush()
			}
		}
		if ch.Usage != nil {
			b, _ := json.Marshal(map[string]any{"response": "", "usage": ch.Usage})
			fmt.Fprintf(w, "data: %s\n\n", b)
		}
	}
	fmt.Fprint(w, "data: [DONE]\n\n")
}

func (h *Handler) embed(w http.ResponseWriter, model string, in map[string]any) {
	up, ok := h.model(model, true)
	if !ok {
		fail(w, http.StatusBadRequest, "no upstream embedding model configured for "+model+" (set AI_EMBEDDING_MODEL or AI_MODEL_MAP)")
		return
	}
	res, err := h.post("/v1/embeddings", map[string]any{"model": up, "input": in["text"]})
	if err != nil {
		h.unreachable(w, err)
		return
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		h.upstreamErr(w, res)
		return
	}
	var out struct {
		Data []struct {
			Embedding []float64 `json:"embedding"`
		} `json:"data"`
	}
	if json.NewDecoder(res.Body).Decode(&out) != nil || len(out.Data) == 0 {
		fail(w, http.StatusBadGateway, "AI upstream sent an unreadable answer")
		return
	}
	vecs := make([][]float64, len(out.Data))
	for i, d := range out.Data {
		vecs[i] = d.Embedding
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"shape": []int{len(vecs), len(vecs[0])}, "data": vecs})
}
