//go:build js && wasm

package main

// POST /users {name} -> insert (run), GET /users -> all, GET /users/<id> -> first, DELETE /users/<id>,
// POST /batch (two inserts atomically), POST /fail (a batch that rolls back). Same API as d1-users.
import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/dply-io/workerkit/sdk/go/worker"
)

func main() {
	worker.Serve(func(ctx context.Context, env *worker.Env, r *worker.Request) (*worker.Response, error) {
		db := env.D1("DB")
		if err := db.Exec(ctx, "CREATE TABLE IF NOT EXISTS users (id INTEGER PRIMARY KEY, name TEXT NOT NULL)"); err != nil {
			return nil, err
		}
		path := r.Parse().Path
		switch {
		case path == "/users" && r.Method == "POST":
			var in struct{ Name string }
			if err := json.Unmarshal(r.Body, &in); err != nil {
				return worker.Text(400, "bad json\n"), nil
			}
			res, err := db.Prepare("INSERT INTO users (name) VALUES (?1)").Bind(in.Name).Run(ctx)
			if err != nil {
				return nil, err
			}
			return worker.JSON(200, map[string]any{"id": res.Meta.LastRowID, "changes": res.Meta.Changes})
		case path == "/users":
			res, err := db.Prepare("SELECT * FROM users ORDER BY id").All(ctx)
			if err != nil {
				return nil, err
			}
			return worker.JSON(200, res.Results)
		case strings.HasPrefix(path, "/users/"):
			id, err := strconv.Atoi(strings.TrimPrefix(path, "/users/"))
			if err != nil {
				return worker.Text(404, "not found\n"), nil
			}
			if r.Method == "DELETE" {
				res, err := db.Prepare("DELETE FROM users WHERE id = ?").Bind(id).Run(ctx)
				if err != nil {
					return nil, err
				}
				return worker.JSON(200, map[string]any{"deleted": res.Meta.Changes})
			}
			var row map[string]any
			ok, err := db.Prepare("SELECT * FROM users WHERE id = ?").Bind(id).First(ctx, &row)
			if err != nil {
				return nil, err
			}
			if !ok {
				return worker.Text(404, "not found\n"), nil
			}
			return worker.JSON(200, row)
		case path == "/batch":
			ins := db.Prepare("INSERT INTO users (name) VALUES (?)")
			res, err := db.Batch(ctx, ins.Bind("batch-a"), ins.Bind("batch-b"), db.Prepare("SELECT count(*) AS n FROM users"))
			if err != nil {
				return nil, err
			}
			return worker.JSON(200, map[string]any{"count": res[2].Results[0]["n"]})
		case path == "/fail":
			_, err := db.Batch(ctx, db.Prepare("INSERT INTO users (name) VALUES ('ghost')"), db.Prepare("INSERT INTO missing VALUES (1)"))
			var row struct{ N int }
			db.Prepare("SELECT count(*) AS n FROM users WHERE name = 'ghost'").First(ctx, &row)
			msg := ""
			if err != nil {
				msg = err.Error()
			}
			if len(msg) > 80 {
				msg = msg[:80]
			}
			return worker.JSON(200, map[string]any{"error": msg, "ghostRows": row.N})
		}
		return worker.Text(404, "not found\n"), nil
	})
}
