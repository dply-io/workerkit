package queues

import (
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

type fakeHost struct {
	cons  []Consumer
	reply func(c Consumer, msgs []Msg) (Result, error)
	got   map[string][]Msg // queue -> every batch flattened
}

func (f *fakeHost) Consumers() []Consumer { return f.cons }
func (f *fakeHost) DeliverQueue(c Consumer, m []Msg) (Result, error) {
	f.got[c.Queue] = append(f.got[c.Queue], m...)
	return f.reply(c, m)
}

func broker(store Store, f *fakeHost) *Broker {
	return &Broker{Store: store, Host: f, Resolve: func(t string) (string, bool) { return "t1", t == "tok" }, Lease: time.Minute, busy: map[Key]bool{}}
}

func send(t *testing.T, b *Broker, queue, path, body string, hdr ...string) {
	t.Helper()
	r := httptest.NewRequest("POST", path, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer tok")
	r.Header.Set("X-Queue", queue)
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	w := httptest.NewRecorder()
	b.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("send %s: %d %s", path, w.Code, w.Body)
	}
}

func suite(t *testing.T, store Store) {
	q := "jobs" + strconv.FormatInt(time.Now().UnixNano(), 36) // fresh queue per run (Valkey keeps state)
	dlq := q + "-dlq"
	f := &fakeHost{got: map[string][]Msg{}}
	f.cons = []Consumer{{Tenant: "t1", Queue: q, Worker: "w", MaxBatchSize: 2, MaxBatchTimeout: 1, MaxRetries: 1, DeadLetterQueue: dlq},
		{Tenant: "t1", Queue: dlq, Worker: "w", MaxBatchSize: 10, MaxRetries: -1}}
	b := broker(store, f)
	main, dead := f.cons[0], f.cons[1]
	k := Key{"t1", q}
	now := time.Now()

	// a lone message waits for the batch timeout, then goes out; ack removes it
	send(t, b, q, "/message", `{"n":1}`, "X-Msg-Fmt", "json")
	// peek shows it without claiming it
	if p, err := store.Peek(k, 10); err != nil || len(p) != 1 || string(p[0].Body) != `{"n":1}` || p[0].ContentType != "json" || p[0].Attempts != 0 || p[0].Due.After(time.Now()) {
		t.Fatalf("peek: %v %+v", err, p)
	}
	f.reply = func(Consumer, []Msg) (Result, error) { return Result{Outcome: "ok"}, nil }
	if err := b.deliver(main, now); err != nil || len(f.got[q]) != 0 {
		t.Fatalf("delivered before the batch timeout: %v %v", err, f.got[q])
	}
	if err := b.deliver(main, now.Add(2*time.Second)); err != nil || len(f.got[q]) != 1 || f.got[q][0].Attempts != 1 || string(f.got[q][0].Body) != `{"n":1}` || f.got[q][0].ContentType != "json" {
		t.Fatalf("first delivery: %v %+v", err, f.got[q])
	}
	if n, _ := store.Size(k); n != 0 {
		t.Fatalf("acked message still stored: %d", n)
	}

	// a full batch goes out at once; one message retried, one explicitly acked despite a batch retry
	f.got = map[string][]Msg{}
	send(t, b, q, "/batch", `{"messages":[{"contentType":"text","body":"YQ=="},{"contentType":"text","body":"Yg=="}]}`)
	var ids []string
	f.reply = func(c Consumer, m []Msg) (Result, error) {
		ids = []string{m[0].ID, m[1].ID}
		r := Result{Outcome: "ok", ExplicitAcks: []string{m[0].ID}}
		r.RetryBatch.Retry = true
		r.RetryBatch.DelaySeconds = 30
		return r, nil
	}
	t0 := now.Add(10 * time.Second)
	if err := b.deliver(main, t0); err != nil || len(f.got[q]) != 2 {
		t.Fatalf("batch delivery: %v %v", err, f.got[q])
	}
	if n, _ := store.Size(k); n != 1 {
		t.Fatalf("want 1 message left (the retried one), have %d", n)
	}
	f.got = map[string][]Msg{}
	if n, _, _ := store.Pending(k, t0.Add(5*time.Second)); n != 0 {
		t.Fatal("retry delay ignored")
	}
	// second failed attempt exhausts maxRetries=1 (2 attempts): the message moves to the DLQ
	f.reply = func(c Consumer, m []Msg) (Result, error) { return Result{Outcome: "exception"}, nil }
	if err := b.deliver(main, t0.Add(40*time.Second)); err != nil || len(f.got[q]) != 1 || f.got[q][0].Attempts != 2 || f.got[q][0].ID != ids[1] {
		t.Fatalf("second attempt: %v %+v", err, f.got[q])
	}
	if n, _ := store.Size(k); n != 0 {
		t.Fatalf("exhausted message not removed: %d", n)
	}
	f.got = map[string][]Msg{}
	f.reply = func(Consumer, []Msg) (Result, error) { return Result{Outcome: "ok"}, nil }
	if err := b.deliver(dead, t0.Add(50*time.Second)); err != nil || len(f.got[dlq]) != 1 || string(f.got[dlq][0].Body) != "b" {
		t.Fatalf("dead letter: %v %+v", err, f.got[dlq])
	}

	// delayed message is invisible until due; per-message retryMessages delay
	send(t, b, q, "/message", "later", "X-Msg-Fmt", "text", "X-Msg-Delay-Secs", "60")
	if n, _, _ := store.Pending(k, time.Now().Add(30*time.Second)); n != 0 {
		t.Fatal("delayed message already pending")
	}
	if n, _, _ := store.Pending(k, time.Now().Add(61*time.Second)); n != 1 {
		t.Fatal("delayed message never became due")
	}
	// unauthorized producers are refused
	r := httptest.NewRequest("POST", "/message", strings.NewReader("x"))
	r.Header.Set("X-Queue", q)
	w := httptest.NewRecorder()
	b.ServeHTTP(w, r)
	if w.Code != 401 {
		t.Fatalf("no token: %d", w.Code)
	}
}

func TestMemory(t *testing.T) { suite(t, NewMemory()) }

func TestValkey(t *testing.T) {
	a := os.Getenv("VALKEY_ADDR")
	if a == "" {
		t.Skip("VALKEY_ADDR not set")
	}
	suite(t, NewValkey(a, os.Getenv("VALKEY_PASSWORD")))
}
