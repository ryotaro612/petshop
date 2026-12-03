package main

import (
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"

	"github.com/ryotaro612/petshop/app"
	"github.com/ryotaro612/petshop/db"
)

func main() {
	c, err := app.ParseArgs(os.Args[1:], os.Stderr)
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
	slog.Info("database opened", "path", c.DBPath)
	slog.Info("rembg", "path", c.RembgPath)

	// Set by `make run` / `make dev` through op run from the 1Password reference in .env.
	runpodAPIKey := os.Getenv("RUNPOD_API_KEY")
	if runpodAPIKey == "" {
		slog.Warn("RUNPOD_API_KEY is not set; Runpod features will not work")
	}

	addr := fmt.Sprintf("127.0.0.1:%d", c.Port)
	slog.Info("listening", "url", "http://"+addr)
	if err := http.ListenAndServe(addr, app.NewMux(runpodAPIKey, db)); err != nil {
		slog.Error("server stopped", "err", err)
		os.Exit(1)
	}
}
