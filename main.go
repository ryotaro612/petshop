package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ryotaro612/petshop/app"
	"github.com/ryotaro612/petshop/db"
	"github.com/ryotaro612/petshop/runpod"
)

// shutdownDeadline bounds how long work in progress may continue after
// Ctrl-C; make dev's air waits a little longer (kill_delay in .air.toml).
const shutdownDeadline = 30 * time.Second

func main() {
	c, err := app.ParseArgs(os.Args[1:], os.Getenv, os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		os.Exit(0)
	}
	if err != nil {
		os.Exit(2)
	}
	slog.SetDefault(app.NewLogger(os.Stderr, c.LogLevel))

	db, err := db.Open(c.DBPath)
	if err != nil {
		slog.Error("database", "err", err)
		os.Exit(1)
	}
	defer db.Close()

	// Ctrl-C or SIGTERM starts the shutdown; it does not end the app's context.
	signaled, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()
	// The handlers share appCtx. It ends only at the shutdown deadline, so
	// requests in progress can finish first.
	appCtx, cancelApp := context.WithCancel(context.Background())
	defer cancelApp()

	addr := fmt.Sprintf("127.0.0.1:%d", c.Port)
	// One HTTP client for every outgoing call, so they share a connection pool.
	httpClient := &http.Client{Timeout: 15 * time.Second}
	server := &http.Server{Addr: addr, Handler: app.NewMux(appCtx, runpod.New(c.RunpodAPIKey, httpClient), db)}
	served := make(chan error, 1)
	go func() { served <- server.ListenAndServe() }()
	slog.Info("listening", "url", "http://"+addr)
	select {
	case err := <-served:
		slog.Error("server stopped", "err", err)
		os.Exit(1)
	case <-signaled.Done():
	}
	// A second Ctrl-C now stops the app at once.
	stopSignals()

	// Stop accepting connections, and let requests in progress finish until
	// the deadline; then cancel what is left.
	slog.Info("shutting down", "deadline", shutdownDeadline.String())
	deadline, cancel := context.WithTimeout(context.Background(), shutdownDeadline)
	defer cancel()
	if err := server.Shutdown(deadline); err != nil {
		slog.Warn("requests still running at the deadline are canceled", "err", err)
	}
}
