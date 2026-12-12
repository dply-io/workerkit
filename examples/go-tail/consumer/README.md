# go-tail/consumer

The consumer of the Go tail example (the JS twin is [tail](../../tail)): its Tail handler records every invocation of go-tail-producer in KV; GET / lists them.

```
workers/examples/go-tail/consumer/build.sh && workers/examples/go-tail/producer/build.sh
workerkit dev --dir workers/examples/go-tail/consumer --dir workers/examples/go-tail/producer
GET /hello  then  GET /events   (X-Worker: go-tail-producer)
```
