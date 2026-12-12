//go:build js && wasm

package worker

import (
	"context"
	"errors"
	"syscall/js"
)

// AI is the Workers AI binding.
type AI struct{ Binding }

// AI returns the Workers AI binding bound as name.
func (e *Env) AI(name string) AI { return AI{e.Binding(name)} }

// Run runs model on input and decodes the JSON answer into out (a map, or your struct). A streaming
// answer (input {"stream": true}) is buffered: use RunText for it.
func (a AI) Run(ctx context.Context, model string, input, out any) error {
	return a.CallJSON(ctx, out, "run", model, input)
}

// RunText is Run for a streaming model: the whole event stream as text.
func (a AI) RunText(ctx context.Context, model string, input any) (string, error) {
	v, err := a.Call(ctx, "run", model, input)
	if err != nil {
		return "", err
	}
	b, err := ReadAll(ctx, v)
	return string(b), err
}

// Analytics is an Analytics Engine dataset binding.
type Analytics struct{ Binding }

// Analytics returns the dataset bound as name.
func (e *Env) Analytics(name string) Analytics { return Analytics{e.Binding(name)} }

// DataPoint is one Analytics Engine row.
type DataPoint struct {
	Indexes []string  `json:"indexes,omitempty"`
	Blobs   []string  `json:"blobs,omitempty"`
	Doubles []float64 `json:"doubles,omitempty"`
}

// WriteDataPoint records p; it does not wait for the write.
func (a Analytics) WriteDataPoint(p DataPoint) error {
	_, err := a.Call(context.Background(), "writeDataPoint", p)
	return err
}

// RateLimit is a rate limit binding.
type RateLimit struct{ Binding }

// RateLimit returns the limiter bound as name.
func (e *Env) RateLimit(name string) RateLimit { return RateLimit{e.Binding(name)} }

// Limit counts a request against key and reports whether it is within the limit.
func (r RateLimit) Limit(ctx context.Context, key string) (bool, error) {
	v, err := r.Call(ctx, "limit", map[string]any{"key": key})
	if err != nil {
		return false, err
	}
	return v.Get("success").Bool(), nil
}

// Secret is a Secrets Store secret binding.
type Secret struct{ Binding }

// Secret returns the store secret bound as name.
func (e *Env) Secret(name string) Secret { return Secret{e.Binding(name)} }

// Get reads the secret's value.
func (s Secret) Get(ctx context.Context) (string, error) {
	v, err := s.Call(ctx, "get")
	return v.String(), err
}

// Hyperdrive is a Hyperdrive binding: the connection details, not a connection (the standard library has
// no Postgres or MySQL client, and a pure-Go driver would need Go's net.Conn over the Worker's connect()).
type Hyperdrive struct {
	Host, User, Password, Database, ConnectionString string
	Port                                             int
}

// Hyperdrive returns the details of the Hyperdrive binding bound as name.
func (e *Env) Hyperdrive(name string) (Hyperdrive, error) {
	v := e.v.Get(name)
	if v.Type() != js.TypeObject {
		return Hyperdrive{}, errors.New("hyperdrive " + name + ": " + js.Global().Get("String").Invoke(v).String())
	}
	return Hyperdrive{v.Get("host").String(), v.Get("user").String(), v.Get("password").String(), v.Get("database").String(), v.Get("connectionString").String(), v.Get("port").Int()}, nil
}

// Email is a send_email binding.
type Email struct{ Binding }

// Email returns the send_email binding bound as name.
func (e *Env) Email(name string) Email { return Email{e.Binding(name)} }

// Mail is a message for Send.
type Mail struct {
	From    any      `json:"from"` // "a@b" or {"email": "a@b", "name": "A"}
	To      []string `json:"to"`
	Subject string   `json:"subject"`
	Text    string   `json:"text,omitempty"`
	HTML    string   `json:"html,omitempty"`
}

// Send sends m and returns the binding's answer (message id).
func (m Email) Send(ctx context.Context, msg Mail) (out map[string]any, err error) {
	return out, m.CallJSON(ctx, &out, "send", msg)
}

// SendRaw sends hand-written MIME. The example must import EmailMessage in its JS glue (extra/email.js):
// Go cannot import "cloudflare:email".
func (m Email) SendRaw(ctx context.Context, from, to, raw string) (out map[string]any, err error) {
	c := js.Global().Get("__EmailMessage")
	if c.IsUndefined() {
		return nil, errors.New("SendRaw needs globalThis.__EmailMessage (see the send-email example's email.js)")
	}
	return out, m.CallJSON(ctx, &out, "send", c.New(from, to, raw))
}

// Workflow is a Workflows binding. The workflow class itself stays in JS (WorkflowEntrypoint).
type Workflow struct{ Binding }

// Workflow returns the workflow bound as name.
func (e *Env) Workflow(name string) Workflow { return Workflow{e.Binding(name)} }

// Instance is one run of a workflow.
type Instance struct {
	ID string
	b  Binding
}

// Create starts a run. id may be "" (generated); params is the event payload.
func (w Workflow) Create(ctx context.Context, id string, params any) (Instance, error) {
	o := map[string]any{"params": params}
	if id != "" {
		o["id"] = id
	}
	v, err := w.Call(ctx, "create", o)
	if err != nil {
		return Instance{}, err
	}
	return Instance{v.Get("id").String(), Binding{v, "workflow instance"}}, nil
}

// Get returns a run by id.
func (w Workflow) Get(ctx context.Context, id string) (Instance, error) {
	v, err := w.Call(ctx, "get", id)
	return Instance{id, Binding{v, "workflow instance"}}, err
}

// Status returns the run's status as JSON-decoded fields (status, error, output).
func (i Instance) Status(ctx context.Context) (out map[string]any, err error) {
	return out, i.b.CallJSON(ctx, &out, "status")
}

// SendEvent delivers an event a step is waiting for.
func (i Instance) SendEvent(ctx context.Context, typ string, payload any) error {
	_, err := i.b.Call(ctx, "sendEvent", map[string]any{"type": typ, "payload": payload})
	return err
}

// Pause, Resume and Terminate control a run.
func (i Instance) Pause(ctx context.Context) error  { _, err := i.b.Call(ctx, "pause"); return err }
func (i Instance) Resume(ctx context.Context) error { _, err := i.b.Call(ctx, "resume"); return err }
func (i Instance) Terminate(ctx context.Context) error {
	_, err := i.b.Call(ctx, "terminate")
	return err
}
