# go-tail/producer

The producer of the Go tail example (the JS twin is [tail](../../tail)): every invocation is reported to go-tail-consumer; GET /events shows what it recorded; GET /boom fails.

```
workers/examples/go-tail/consumer/build.sh && workers/examples/go-tail/producer/build.sh
workerkit dev --dir workers/examples/go-tail/consumer --dir workers/examples/go-tail/producer
GET /hello  then  GET /events   (X-Worker: go-tail-producer)
```
