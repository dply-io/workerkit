// go-state-store is a net/http backend that keeps its state in an actor instead of a database: a
// guestbook whose entries live in the actors-chat "chat" actor (SQLite inside a Durable Object).
//
//	workerkit serve --dir workers/examples/actors-chat --addr 127.0.0.1:8100 &
//	go run ./examples/go-state-store -actors http://127.0.0.1:8100 -worker actors-chat -listen :8080
//	curl -d '{"who":"ann","text":"hi"}' localhost:8080/book/home   # add an entry to book "home"
//	curl localhost:8080/book/home                                  # list them
//	open http://localhost:8080/                                    # the demo page
package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/dply-io/workerkit/sdk/go/actors"
)

//go:embed page.html
var page []byte // the demo page served at /

type server struct{ chat actors.Namespace }

func (s *server) book(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	room := s.chat.GetOrCreate(r.PathValue("name")) // one actor per book; the actor is the store
	var out any
	var err error
	switch r.Method {
	case http.MethodPost:
		var in struct{ Who, Text string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in) != nil || in.Text == "" {
			http.Error(w, `{"error":"want {who, text}"}`, http.StatusBadRequest)
			return
		}
		err = room.Call(ctx, &out, "say", in.Who, in.Text)
	default:
		err = room.Call(ctx, &out, "history", 100)
	}
	var ae *actors.Error
	switch {
	case errors.As(err, &ae):
		http.Error(w, ae.Error(), http.StatusBadGateway)
	case err != nil:
		http.Error(w, err.Error(), http.StatusBadGateway)
	default:
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(out)
	}
}

func main() {
	listen := flag.String("listen", "127.0.0.1:8080", "address to serve on")
	url := flag.String("actors", "http://127.0.0.1:8100", "worker URL or hosted actor API URL")
	worker := flag.String("worker", "", "X-Worker header for a local workerkit")
	flag.Parse()
	opts := []actors.Option{actors.WithToken(os.Getenv("DPLY_ACTORS_TOKEN"))}
	if *worker != "" {
		opts = append(opts, actors.WithHeader("X-Worker", *worker))
	}
	s := &server{actors.New(*url, opts...).Actor("chat")}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(page)
	})
	mux.HandleFunc("GET /book/{name}", s.book)
	mux.HandleFunc("POST /book/{name}", s.book)
	log.Printf("guestbook on %s, state in actors at %s", *listen, *url)
	log.Fatal(http.ListenAndServe(*listen, mux))
}
