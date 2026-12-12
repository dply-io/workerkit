//go:build js && wasm

package main

// GET / -> the Hyperdrive binding's fields (never the password). Same as the JSON of hyperdrive-pg's GET /.
// The notes endpoints need a Postgres client, and the Go standard library has none: a pure-Go driver over the
// Worker's connect() sockets is the missing piece (see the SDK docs), so they answer 501.
import (
	"context"
	"strings"

	"github.com/dply-io/workerkit/sdk/go/worker"
)

func main() {
	worker.Serve(func(ctx context.Context, env *worker.Env, r *worker.Request) (*worker.Response, error) {
		hd, err := env.Hyperdrive("DB")
		if err != nil { // until a connection string is set the binding is only a message
			return worker.Text(503, err.Error()+"\n"), nil
		}
		switch r.Parse().Path {
		case "/":
			return worker.JSON(200, map[string]any{"host": hd.Host, "port": hd.Port, "user": hd.User, "database": hd.Database,
				"connectionStringHasPassword": strings.Contains(hd.ConnectionString, hd.Password)})
		case "/notes":
			return worker.Text(501, "no Postgres client in the Go standard library\n"), nil
		}
		return worker.Text(404, "not found\n"), nil
	})
}
