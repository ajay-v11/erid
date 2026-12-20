package core

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"
)

// Version is set at build time with -ldflags "-X .../core.Version=...".
var Version = "dev"

// NewMux returns the base routes every build has. Modules add their own.
func NewMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte("ok " + Version + "\n"))
	})
	return mux
}

// Serve runs the HTTP server until ctx is cancelled, then shuts down
// cleanly, giving in-flight requests a few seconds to finish. onShutdown
// hooks run as shutdown starts, so long-lived streams can end themselves
// instead of holding the server open.
func Serve(ctx context.Context, addr string, h http.Handler, log *slog.Logger, onShutdown ...func()) error {
	srv := &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	for _, f := range onShutdown {
		srv.RegisterOnShutdown(f)
	}
	errc := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", addr, "version", Version)
		errc <- srv.ListenAndServe()
	}()
	select {
	case err := <-errc:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	log.Info("shutting down")
	return srv.Shutdown(shutdownCtx)
}
