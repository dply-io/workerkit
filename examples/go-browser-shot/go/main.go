//go:build js && wasm

// GET /?url=https://example.com loads the page in a real browser through the Browser binding, speaks the Chrome
// DevTools Protocol over a WebSocket (Go goroutine on the socket's messages), reads the title and captures a PNG.
// Same API as browser-shot (&image=1 adds the PNG as base64).
package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"regexp"
	"time"

	"github.com/dply-io/workerkit/sdk/go/worker"
)

var allowed = regexp.MustCompile(`^(https?:|data:text/html,)`)

type cdp struct {
	ws     *worker.WebSocket
	id     int
	events []string
}

type msg struct {
	ID     int
	Method string
	Result json.RawMessage
	Error  *struct{ Message string }
}

// next reads one message, or fails after d.
func (c *cdp) next(d time.Duration) (m msg, err error) {
	select {
	case s, ok := <-c.ws.In:
		if !ok {
			return m, errors.New("devtools socket closed")
		}
		return m, json.Unmarshal([]byte(s), &m)
	case <-time.After(d):
		return m, errors.New("devtools timeout")
	}
}

func (c *cdp) send(method string, params map[string]any, session string) (json.RawMessage, error) {
	c.id++
	req := map[string]any{"id": c.id, "method": method, "params": params}
	if session != "" {
		req["sessionId"] = session
	}
	b, _ := json.Marshal(req)
	c.ws.Send(string(b))
	for {
		m, err := c.next(10 * time.Second)
		if err != nil {
			return nil, err
		}
		if m.ID == c.id {
			if m.Error != nil {
				return nil, errors.New(method + ": " + m.Error.Message)
			}
			return m.Result, nil
		}
		if m.Method != "" {
			c.events = append(c.events, m.Method)
		}
	}
}

// waitLoad reads events until the page's load event (at most 5 s).
func (c *cdp) waitLoad() {
	for _, e := range c.events {
		if e == "Page.loadEventFired" {
			return
		}
	}
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); {
		m, err := c.next(time.Until(end))
		if err != nil || m.Method == "Page.loadEventFired" {
			return
		}
	}
}

func main() {
	worker.Serve(func(ctx context.Context, env *worker.Env, r *worker.Request) (*worker.Response, error) {
		target := r.Query("url")
		if target == "" {
			target = "data:text/html,<title>dply base browser</title><h1 style='color:teal'>Hello from a Worker</h1>"
		}
		if !allowed.MatchString(target) {
			return worker.Text(400, "url must be http(s)\n"), nil
		}
		browser := env.Fetcher("BROWSER")
		res, err := browser.Get(ctx, "http://browser/v1/acquire")
		if err != nil {
			return nil, err
		}
		var sess struct {
			SessionID string `json:"sessionId"`
		}
		if err := json.Unmarshal(res.Body, &sess); err != nil {
			return nil, err
		}
		ws, err := browser.WebSocket(ctx, "http://browser/v1/connectDevtools?browser_session="+sess.SessionID)
		if err != nil {
			return nil, err
		}
		defer ws.Close()
		c := &cdp{ws: ws}
		var t struct {
			TargetID string `json:"targetId"`
		}
		var a struct {
			SessionID string `json:"sessionId"`
		}
		var title struct{ Result struct{ Value string } }
		var shot struct{ Data string }
		steps := []struct {
			method string
			params map[string]any
			page   bool
			out    any
		}{
			{"Target.createTarget", map[string]any{"url": "about:blank"}, false, &t},
			{"Target.attachToTarget", nil, false, &a},
			{"Page.enable", nil, true, nil},
			{"Page.navigate", map[string]any{"url": target}, true, nil},
			{"Runtime.evaluate", map[string]any{"expression": "document.title"}, true, &title},
			{"Page.captureScreenshot", map[string]any{"format": "png"}, true, &shot},
		}
		for _, s := range steps {
			params := s.params
			if s.method == "Target.attachToTarget" {
				params = map[string]any{"targetId": t.TargetID, "flatten": true}
			}
			session := ""
			if s.page {
				session = a.SessionID
			}
			raw, err := c.send(s.method, params, session)
			if err != nil {
				return nil, err
			}
			if s.out != nil {
				if err := json.Unmarshal(raw, s.out); err != nil {
					return nil, err
				}
			}
			if s.method == "Page.navigate" {
				c.waitLoad()
			}
		}
		png, _ := base64.StdEncoding.DecodeString(shot.Data)
		out := map[string]any{"title": title.Result.Value, "screenshotPngBytes": len(png), "pngMagic": string(png[1:4])}
		if r.Query("image") != "" {
			out["png"] = shot.Data
		}
		return worker.JSON(200, out)
	})
}
