package app

import (
	"io"
	"log/slog"
	"testing"
)

// withKey stands in for os.Getenv with the Runpod API key set.
func withKey(name string) string {
	if name == "RUNPOD_API_KEY" {
		return "test-key"
	}
	return ""
}

func withoutKey(string) string { return "" }

func TestParseArgs(t *testing.T) {
	t.Parallel()
	defaults := Config{LogLevel: slog.LevelInfo, Port: 8790, DBPath: "petshop.sqlite", RembgPath: ".venv/bin/rembg", FFmpegPath: "ffmpeg", RunpodAPIKey: "test-key"}
	with := func(change func(*Config)) Config {
		c := defaults
		change(&c)
		return c
	}
	tests := []struct {
		name string
		args []string
		want Config
	}{
		{name: "defaults", args: nil, want: defaults},
		{name: "both flags", args: []string{"-log-level", "debug", "-port", "9000"}, want: with(func(c *Config) { c.LogLevel, c.Port = slog.LevelDebug, 9000 })},
		{name: "level is case-insensitive", args: []string{"-log-level=WARN"}, want: with(func(c *Config) { c.LogLevel = slog.LevelWarn })},
		{name: "db path", args: []string{"-db", "/tmp/x.sqlite"}, want: with(func(c *Config) { c.DBPath = "/tmp/x.sqlite" })},
		{name: "rembg path", args: []string{"-rembg", "/opt/rembg/bin/rembg"}, want: with(func(c *Config) { c.RembgPath = "/opt/rembg/bin/rembg" })},
		{name: "ffmpeg path", args: []string{"-ffmpeg", "/opt/homebrew/bin/ffmpeg"}, want: with(func(c *Config) { c.FFmpegPath = "/opt/homebrew/bin/ffmpeg" })},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := ParseArgs(tt.args, withKey, io.Discard)

			if err != nil || got != tt.want {
				t.Errorf("ParseArgs(%q) = %+v, %v; want %+v", tt.args, got, err, tt.want)
			}
		})
	}
}

func TestParseArgsRejects(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		args   []string
		getenv func(string) string
	}{
		{name: "empty rembg path", args: []string{"-rembg", ""}, getenv: withKey},
		{name: "empty ffmpeg path", args: []string{"-ffmpeg", ""}, getenv: withKey},
		{name: "empty db path", args: []string{"-db", ""}, getenv: withKey},
		{name: "unknown level", args: []string{"-log-level", "verbose"}, getenv: withKey},
		{name: "port too small", args: []string{"-port", "0"}, getenv: withKey},
		{name: "port too large", args: []string{"-port", "70000"}, getenv: withKey},
		{name: "extra argument", args: []string{"extra"}, getenv: withKey},
		{name: "missing Runpod API key", args: nil, getenv: withoutKey},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := ParseArgs(tt.args, tt.getenv, io.Discard)

			if err == nil {
				t.Errorf("ParseArgs(%q) succeeded, want an error", tt.args)
			}
		})
	}
}
