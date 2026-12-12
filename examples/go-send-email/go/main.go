//go:build js && wasm

package main

// GET /simple -> EMAIL.Send({from, to, subject, text, html}); GET /raw -> a hand-written MIME message (an
// EmailMessage built by glue/email.js, since Go cannot import "cloudflare:email"). Same API as send-email.
import (
	"context"
	"html"
	"strconv"
	"strings"
	"time"

	"github.com/dply-io/workerkit/sdk/go/worker"
)

func main() {
	worker.Serve(func(ctx context.Context, env *worker.Env, r *worker.Request) (*worker.Response, error) {
		to, subject, text := r.Query("to"), r.Query("subject"), r.Query("text")
		if to == "" {
			to = "you@example.org"
		}
		if subject == "" {
			subject = "Hello from a worker"
		}
		if text == "" {
			text = "This message was sent by a Worker through the send_email binding."
		}
		if strings.ContainsAny(to, "\r\n<>\t ,;") || strings.ContainsAny(subject, "\r\n") {
			return worker.Text(400, "bad to or subject\n"), nil
		}
		mail := env.Email("EMAIL")
		switch r.Parse().Path {
		case "/simple":
			out, err := mail.Send(ctx, worker.Mail{From: map[string]any{"email": "hello@example.com", "name": "dply base"}, To: []string{to}, Subject: subject, Text: text, HTML: "<p>" + html.EscapeString(text) + "</p>"})
			if err != nil {
				return nil, err
			}
			return worker.JSON(200, out)
		case "/raw":
			raw := "From: hello@example.com\r\nTo: " + to + "\r\nSubject: " + subject + "\r\nMessage-ID: <raw-" + strconv.FormatInt(time.Now().UnixMilli(), 10) + "@example.com>\r\n\r\n" + strings.ReplaceAll(text, "\n", "\r\n") + "\r\n"
			out, err := mail.SendRaw(ctx, "hello@example.com", to, raw)
			if err != nil {
				return nil, err
			}
			return worker.JSON(200, out)
		}
		return worker.Text(404, "not found\n"), nil
	})
}
