// Command cosmos is the single binary of Личный космос 2.0. Roles are selected
// by subcommand.
package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	_ "time/tzdata" // IANA zones with history for every place, even without system tzdata (ARCH §12.2)

	"github.com/dahaev/lichniy_kosmos/backend/internal/app"
	"github.com/dahaev/lichniy_kosmos/backend/internal/platform/config"
	"github.com/dahaev/lichniy_kosmos/backend/internal/platform/observability"
)

// version is set at build time: -ldflags "-X main.version=..."
var version = "dev"

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		usage(os.Stderr)
		return 2
	}

	switch args[0] {
	case "help", "-h", "--help":
		usage(os.Stdout)
		return 0
	case "version":
		fmt.Println(version)
		return 0
	case "serve", "worker", "migrate", "places", "admin":
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", args[0])
		usage(os.Stderr)
		return 2
	}

	cfg, err := config.Load(os.Getenv)
	if err != nil {
		fmt.Fprintf(os.Stderr, "configuration error:\n%v\n", err)
		return 1
	}
	log := observability.NewLogger(os.Stdout, cfg.LogLevel, cfg.LogFormat == config.LogText).
		With(slog.String("version", version))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	switch args[0] {
	case "serve":
		withWorker := false
		for _, a := range args[1:] {
			switch a {
			case "--with-worker":
				withWorker = true
			default:
				fmt.Fprintf(os.Stderr, "unknown serve flag %q\n", a)
				return 2
			}
		}
		err = app.Serve(ctx, cfg, log, withWorker)
	case "worker":
		err = app.Work(ctx, cfg, log)
	case "migrate":
		err = app.Migrate(ctx, cfg, os.Stdout, args[1:])
	case "places":
		err = app.ImportPlaces(ctx, cfg, os.Stdout, args[1:])
	case "admin":
		err = app.Admin(ctx, cfg, os.Stdout, args[1:])
	}
	if err != nil {
		log.Error("command failed", slog.String("command", args[0]), slog.Any("error", err))
		return 1
	}
	return 0
}

func usage(w io.Writer) {
	fmt.Fprint(w, `Usage: cosmos <command>

Commands:
  serve [--with-worker]  run the HTTP API (and the generation worker)
  worker           run only the generation worker
  migrate up       apply pending database migrations
  migrate status   list migrations and their state
  places import DIR  replace the place directory with a GeoNames dump in DIR
  admin codes …    owner code operations (create, issue, export, block, dev)
  admin generation …  review-list, requeue, resume-paused (ARCH §13.8)
  version          print build version

Configuration is read from COSMOS_* environment variables (see .env.example).
`)
}
