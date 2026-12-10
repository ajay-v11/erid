// Command erid is the whole Erid backend: `erid serve` runs the server.
// Admin subcommands (`erid auth ...`) are added with the auth module.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/ajay-v11/erid/server/core"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	var err error
	switch cmd {
	case "serve":
		err = serve(log)
	case "version":
		fmt.Println(core.Version)
	default:
		fmt.Fprintf(os.Stderr, "usage: erid [serve|version]\n")
		os.Exit(2)
	}
	if err != nil {
		log.Error("exit", "err", err)
		os.Exit(1)
	}
}

func serve(log *slog.Logger) error {
	cfg, err := core.LoadConfig()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	mux := core.NewMux()
	// Placeholder until the web app is embedded.
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("Erid\n"))
	})
	return core.Serve(ctx, cfg.Addr, mux, log)
}
