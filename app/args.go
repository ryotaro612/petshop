package app

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
)

// Config holds the settings read from the command line and the environment.
type Config struct {
	LogLevel slog.Level
	Port     int
	DBPath   string
	// RembgPath is the rembg command used to remove backgrounds.
	RembgPath string
	// FFmpegPath is the ffmpeg command used to take frames out of videos.
	FFmpegPath string
	// RunpodAPIKey comes from RUNPOD_API_KEY, which op run sets from the
	// 1Password reference in .env; never from a flag, which would show it in ps.
	RunpodAPIKey string
}

// ParseArgs reads the command-line flags (without the program name) and the
// environment through getenv (os.Getenv in main). Like the flag package, it
// writes errors and usage to output itself.
func ParseArgs(args []string, getenv func(string) string, output io.Writer) (Config, error) {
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
	c.RunpodAPIKey = getenv("RUNPOD_API_KEY")
	if c.RunpodAPIKey == "" {
		err := errors.New("RUNPOD_API_KEY is not set; start the app with make run or make dev, which read it from 1Password")
		fmt.Fprintln(output, err)
		return Config{}, err
	}
	return c, nil
}
