package main

import (
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"

	"github.com/ryotaro612/petshop/app"
)

// Datastar, the Carbon Web Components bundle and the page styles, written to tmp/ by make.
//
//go:embed tmp/datastar.js tmp/carbon.js tmp/app.css
var assets embed.FS

func main() {
	c, err := app.ParseArgs(os.Args[1:], os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		os.Exit(0)
	}
	if err != nil {
		os.Exit(2)
	}
	slog.SetDefault(app.NewLogger(os.Stderr, c.LogLevel))

	db, err := app.OpenDB(c.DBPath)
	if err != nil {
		slog.Error("database", "err", err)
		os.Exit(1)
	}
	defer db.Close()
	slog.Info("database opened", "path", c.DBPath)

	static, err := fs.Sub(assets, "tmp")
	if err != nil {
		slog.Error("embedded assets", "err", err)
		os.Exit(1)
	}
	mux := app.NewMux(
		app.NewStaticHandler(static),
		app.NewVideoPageHandler(),
		app.NewBillingPageHandler(),
		app.NewHealthHandler(),
	)
	addr := fmt.Sprintf("127.0.0.1:%d", c.Port)
	slog.Info("listening", "url", "http://"+addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		slog.Error("server stopped", "err", err)
		os.Exit(1)
	}
}
