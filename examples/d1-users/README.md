# d1-users

A users table in D1 (SQLite): add a user, list, look one up, delete, and see the raw row format. Two buttons show transactions: a batch of inserts that commits together, and a batch whose second statement fails so the first is rolled back.

## Uses

D1 database `DB` (`exec`, `prepare().bind().run/all/first/raw`, `batch`).

## Run it locally

```
workerkit dev workers/examples/d1-users
```

Then open `http://d1-users.localhost:8787` (change the port with `--listen 127.0.0.1:<port>`; the `X-Worker: d1-users` header also works for API calls). Local settings: `wrangler.toml`.

Needs libSQL `sqld` with namespaces: `D1_SQLD_URL` and `D1_SQLD_ADMIN_URL` (see docs/workers/d1.md for the docker command).

## Deploy it

```
DPLY_TOKEN=... workerkit deploy workers/examples/d1-users
```

Or self-host the engine (docs/workers/self-host.md) and deploy there.

## API

```
POST /users  {"name":"ann"}
-> {"id":1,"changes":1}
```
```
GET /users
-> [{"id":1,"name":"ann"}]
```
```
GET /users/<id>
-> {"id":1,"name":"ann"}
```
```
DELETE /users/<id>
-> {"deleted":1}
```
```
GET /raw
-> [["id","name"],[1,"ann"]]
```
```
POST /batch
-> {"count":3}
```
```
POST /fail
-> {"error":"D1_ERROR: ... no such table: missing","ghostRows":0}
```

## Not covered

No update route, no pagination, no auth. `DELETE /users/<id>` was added for this demo.
