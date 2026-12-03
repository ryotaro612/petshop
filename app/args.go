package app

import (
	"flag"
	"fmt"
	"io"
	"log/slog"
)

// Config holds the settings read from the command line.
type Config struct {
	LogLevel slog.Level
	Port     int
	DBPath   string
	// RembgPath is the rembg command used to remove backgrounds.
	RembgPath string
	// FFmpegPath is the ffmpeg command used to take frames out of videos.
	FFmpegPath string
}

// ParseArgs reads the command-line flags (without the program name). Like the
// flag package, it writes errors and usage to output itself.
func ParseArgs(args []string, output io.Writer) (Config, error) {
	var c Config
	flags := flag.NewFlagSet("petshop", flag.ContinueOnError)
	flags.SetOutput(output)
	flags.TextVar(&c.LogLevel, "log-level", slog.LevelInfo, "logging level: debug, info, warn or error")
	flags.IntVar(&c.Port, "port", 8790, "port to listen on at 127.0.0.1")
	flags.StringVar(&c.DBPath, "db", "petshop.sqlite", "path to the SQLite file, created if it does not exist")
	flags.StringVar(&c.RembgPath, "rembg", ".venv/bin/rembg", "path to the rembg command (make dev and make run install it there)")
	flags.StringVar(&c.FFmpegPath, "ffmpeg", "ffmpeg", "path to the ffmpeg command, or its name on the PATH")
	if err := flags.Parse(args); err != nil {
		return Config{}, err
	}
	fail := func(err error) (Config, error) {
		fmt.Fprintln(output, err)
		flags.Usage()
		return Config{}, err
	}
	if flags.NArg() > 0 {
		return fail(fmt.Errorf("unexpected arguments: %v", flags.Args()))
	}
	if c.Port < 1 || c.Port > 65535 {
		return fail(fmt.Errorf("invalid port %d: must be 1-65535", c.Port))
	}
	// An empty path would make SQLite open a temporary database.
	if c.DBPath == "" {
		return fail(fmt.Errorf("-db must not be empty"))
	}
	if c.RembgPath == "" {
		return fail(fmt.Errorf("-rembg must not be empty"))
	}
	if c.FFmpegPath == "" {
		return fail(fmt.Errorf("-ffmpeg must not be empty"))
	}
	return c, nil
}
