// go-streams appends to and tails a Durable Streams log: the "log" actor of the actors-workflow example.
//
//	workerkit serve --dir workers/examples/actors-workflow --addr 127.0.0.1:8100 &
//	go run ./examples/go-streams -url http://127.0.0.1:8100 -worker actors-workflow
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/dply-io/workerkit/sdk/go/actors"
	"github.com/dply-io/workerkit/sdk/go/streams"
)

func main() {
	url := flag.String("url", "http://127.0.0.1:8100", "worker URL or hosted actor API URL")
	worker := flag.String("worker", "", "X-Worker header for a local workerkit")
	flag.Parse()
	ao := []actors.Option{actors.WithToken(os.Getenv("DPLY_ACTORS_TOKEN"))}
	so := []streams.Option{streams.WithToken(os.Getenv("DPLY_ACTORS_TOKEN"))}
	if *worker != "" {
		ao = append(ao, actors.WithHeader("X-Worker", *worker))
		so = append(so, streams.WithHeader("X-Worker", *worker))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	h := actors.New(*url, ao...).Actor("log").GetOrCreate(fmt.Sprint("go-", time.Now().UnixNano()))
	if err := h.Call(ctx, nil, "create"); err != nil { // the log actor's create action makes the stream
		log.Fatal(err)
	}
	s := streams.Open(h.RequestURL(), so...)
	head, err := s.Head(ctx)
	if err != nil {
		log.Fatal(err)
	}

	// A long-poll tail from the current end; the append below releases it.
	tctx, stop := context.WithCancel(ctx)
	got := make(chan string, 1)
	go s.Tail(tctx, head.NextOffset, func(r streams.Record) error { got <- string(r.Data); return nil })
	time.Sleep(300 * time.Millisecond)
	if _, err := s.Append(ctx, []byte("woke"), streams.AppendOpts{ContentType: "text/plain"}); err != nil {
		log.Fatal(err)
	}
	select {
	case d := <-got:
		fmt.Printf("long-poll tail released by an append: %q\n", d)
	case <-ctx.Done():
		log.Fatal("tail timed out")
	}
	stop()

	p, err := s.Read(ctx, "-1", streams.ReadOpts{})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("read from start: %q, next offset %s, up to date %v\n", p.Data, p.NextOffset, p.UpToDate)

	sctx, scancel := context.WithTimeout(ctx, 10*time.Second)
	defer scancel()
	err = s.SSE(sctx, "-1", func(e streams.SSEEvent) error {
		if e.Type == "data" {
			fmt.Printf("sse data: %q\n", e.Data)
			scancel() // one is enough
		}
		return nil
	})
	if err != nil {
		log.Fatal(err)
	}
}
