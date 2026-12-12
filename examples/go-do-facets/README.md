# go-do-facets

Durable Object facets reached from Go. Same facet as [do-facets](../do-facets), addressed from Go with the [`worker`](../../sdk/go/worker) SDK.

## Uses

Durable Object namespace `PARENT`; the Parent object runs a `Child` facet (own SQLite).

## Build and run locally

```
workers/examples/go-do-facets/build.sh
workerkit dev workers/examples/go-do-facets
```

`GET /a` twice returns `{"facetCount":1}` then `{"facetCount":2}`; `/b` starts at 1. Use the header `X-Worker: go-do-facets`.

## Notes

Partial: the `Parent` class that calls `ctx.facets.get` and the `Child` facet are JavaScript (`glue/facets.js`). Go cannot define a Durable Object class, so it cannot host or define a facet; it addresses the Parent and calls it.
