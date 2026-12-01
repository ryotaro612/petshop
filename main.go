package main

import (
	"embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"

	"github.com/ryotaro612/petshop/app"
)

// Datastar and the Carbon Web Components bundle, written to tmp/ by make.
//
//go:embed tmp/datastar.js tmp/carbon.js
var assets embed.FS

type config struct {
	logLevel slog.Level
	port     int
}

// parseArgs reads the command-line flags (without the program name). Like the
// flag package, it writes errors and usage to output itself.
func parseArgs(args []string, output io.Writer) (config, error) {
	var c config
	flags := flag.NewFlagSet("petshop", flag.ContinueOnError)
	flags.SetOutput(output)
	flags.TextVar(&c.logLevel, "log-level", slog.LevelInfo, "logging level: debug, info, warn or error")
	flags.IntVar(&c.port, "port", 8790, "port to listen on at 127.0.0.1")
	if err := flags.Parse(args); err != nil {
		return config{}, err
	}
	fail := func(err error) (config, error) {
		fmt.Fprintln(output, err)
		flags.Usage()
		return config{}, err
	}
	if flags.NArg() > 0 {
		return fail(fmt.Errorf("unexpected arguments: %v", flags.Args()))
	}
	if c.port < 1 || c.port > 65535 {
		return fail(fmt.Errorf("invalid port %d: must be 1-65535", c.port))
	}
	return c, nil
}

func main() {
	c, err := parseArgs(os.Args[1:], os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		os.Exit(0)
	}
	if err != nil {
		os.Exit(2)
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: c.logLevel})))

	static, err := fs.Sub(assets, "tmp")
	if err != nil {
		slog.Error("embedded assets", "err", err)
		os.Exit(1)
	}
	addr := fmt.Sprintf("127.0.0.1:%d", c.port)
	slog.Info("listening", "url", "http://"+addr)
	if err := http.ListenAndServe(addr, app.Handler(static)); err != nil {
		slog.Error("server stopped", "err", err)
		os.Exit(1)
	}
}
