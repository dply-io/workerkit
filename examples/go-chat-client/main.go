// go-chat-client drives the actors-chat example from Go: one action over HTTP, live "message" events
// over a WebSocket, and an action over that same socket.
//
//	workerkit serve --dir workers/examples/actors-chat --addr 127.0.0.1:8100 &
//	go run ./examples/go-chat-client -url http://127.0.0.1:8100 -worker actors-chat
//
// Hosted: -url https://actors.workers.base.dply.io/v1/actors-chat with DPLY_ACTORS_TOKEN set (no -worker).
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/dply-io/workerkit/sdk/go/actors"
)

type message struct {
	ID   int    `json:"id"`
	Who  string `json:"who"`
	Text string `json:"text"`
}

func main() {
	url := flag.String("url", "http://127.0.0.1:8100", "worker URL or hosted actor API URL")
	worker := flag.String("worker", "", "X-Worker header, for a local workerkit that routes by it")
	room := flag.String("room", fmt.Sprint("go-", time.Now().UnixNano()), "room (actor key)")
	flag.Parse()

	opts := []actors.Option{actors.WithToken(os.Getenv("DPLY_ACTORS_TOKEN"))}
	if *worker != "" {
		opts = append(opts, actors.WithHeader("X-Worker", *worker))
	}
	chat := actors.New(*url, opts...).Actor("chat").GetOrCreate(*room)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	conn, err := chat.Connect(ctx, nil)
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close()
	seen := make(chan message, 8)
	conn.On("message", func(args []json.RawMessage) {
		var m message
		if json.Unmarshal(args[0], &m) == nil {
			fmt.Printf("event  message  #%d %s: %s\n", m.ID, m.Who, m.Text)
			seen <- m
		}
	})

	var sent message
	if err := chat.Call(ctx, &sent, "say", "go", "hello over HTTP"); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("action say (HTTP)  -> #%d\n", sent.ID)
	if err := conn.Call(ctx, &sent, "say", "go", "hello over the socket"); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("action say (WS)    -> #%d\n", sent.ID)

	for got := 0; got < 2; { // our own two messages come back as events
		select {
		case m := <-seen:
			if m.Who == "go" {
				got++
			}
		case <-ctx.Done():
			log.Fatal("timed out waiting for events")
		}
	}
	var hist []message
	if err := chat.Call(ctx, &hist, "history", 10); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("history            -> %d messages\n", len(hist))
}
