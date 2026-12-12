//go:build js && wasm

package worker

import (
	"context"
	"encoding/json"
	"syscall/js"
	"time"
)

// Queue is a queue producer binding.
type Queue struct{ Binding }

// Queue returns the producer bound as name.
func (e *Env) Queue(name string) Queue { return Queue{e.Binding(name)} }

// Send enqueues body (anything JSON encodes). delay is rounded down to seconds.
func (q Queue) Send(ctx context.Context, body any, delay time.Duration) error {
	opts := map[string]any{}
	if delay > 0 {
		opts["delaySeconds"] = int(delay.Seconds())
	}
	_, err := q.Call(ctx, "send", body, opts)
	return err
}

// QueueMessage is one entry of SendBatch.
type QueueMessage struct {
	Body         any `json:"body"`
	DelaySeconds int `json:"delaySeconds,omitempty"`
}

// SendBatch enqueues messages in one call.
func (q Queue) SendBatch(ctx context.Context, msgs ...QueueMessage) error {
	_, err := q.Call(ctx, "sendBatch", msgs)
	return err
}

// Message is one queue message a consumer received.
type Message struct {
	ID       string
	Body     json.RawMessage // the body as JSON
	Attempts int
	v        js.Value
}

// Ack marks the message done; Retry puts it back (after delay).
func (m Message) Ack() { m.v.Call("ack") }

// Retry redelivers the message, after delay if it is positive.
func (m Message) Retry(delay time.Duration) {
	if delay > 0 {
		m.v.Call("retry", map[string]any{"delaySeconds": int(delay.Seconds())})
		return
	}
	m.v.Call("retry")
}

// Batch is what a queue consumer receives.
type Batch struct {
	Queue    string
	Messages []Message
}

func decodeBatch(v js.Value) *Batch {
	b := &Batch{Queue: v.Get("queue").String()}
	ms := v.Get("messages")
	for i := 0; i < ms.Length(); i++ {
		m := ms.Index(i)
		body := js.Global().Get("JSON").Call("stringify", m.Get("body"))
		raw := json.RawMessage("null")
		if body.Type() == js.TypeString {
			raw = json.RawMessage(body.String())
		}
		b.Messages = append(b.Messages, Message{ID: m.Get("id").String(), Body: raw, Attempts: m.Get("attempts").Int(), v: m})
	}
	return b
}

// ScheduledEvent is a cron trigger firing.
type ScheduledEvent struct {
	Cron          string
	ScheduledTime time.Time
}

// TailEvent is one invocation of a worker that names this one in tail_consumers.
type TailEvent struct {
	ScriptName     string `json:"scriptName"`
	Outcome        string `json:"outcome"`
	EventTimestamp int64  `json:"eventTimestamp"`
	Event          struct {
		Request  struct{ URL, Method string } `json:"request"`
		Response struct{ Status int }         `json:"response"`
	} `json:"event"`
	Logs []struct {
		Level   string `json:"level"`
		Message []any  `json:"message"`
	} `json:"logs"`
	Exceptions []struct{ Name, Message string } `json:"exceptions"`
}
