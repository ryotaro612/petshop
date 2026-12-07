package app

import (
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/ryotaro612/petshop/r2"
)

// secrets are the environment variables production needs.
var secrets = map[string]string{
	"RUNPOD_API_KEY":       "test-key",
	"R2_ACCOUNT_ID":        "test-account",
	"R2_ACCESS_KEY_ID":     "test-key-id",
	"R2_SECRET_ACCESS_KEY": "test-secret",
}

// withKey stands in for os.Getenv with every secret set.
func withKey(name string) string { return secrets[name] }

// without stands in for os.Getenv with every secret set but name.
func without(name string) func(string) string {
	return func(n string) string {
		if n == name {
			return ""
		}
		return secrets[n]
	}
}

// bucket is the -r2-bucket flag, which make run passes.
var bucket = []string{"-r2-bucket", "petshop"}

func TestParseArgs(t *testing.T) {
	t.Parallel()
	defaults := Config{LogLevel: slog.LevelInfo, Port: 8790, DBPath: "petshop.sqlite", RembgPath: ".venv/bin/rembg", FFmpegPath: "ffmpeg", FFprobePath: "ffprobe", RunpodAPIKey: "test-key",
		R2:               r2.Config{Bucket: "petshop", AccountID: "test-account", KeyID: "test-key-id", Secret: "test-secret"},
		ShutdownDeadline: 30 * time.Second, VideoPollInterval: 5 * time.Second, FramePollInterval: 2 * time.Second, FakeQueued: 5 * time.Second, FakeRunning: 10 * time.Second}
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

			got, err := ParseArgs(append(bucket, tt.args...), withKey, io.Discard)

			if err != nil || got != tt.want {
				t.Errorf("ParseArgs(%q) = %+v, %v; want %+v", tt.args, got, err, tt.want)
			}
		})
	}
}

// With -fake-video, or without everything the real Runpod and R2 need, the
// app fakes both, and keeps no secret.
func TestParseArgsFakes(t *testing.T) {
	t.Parallel()
	const sample = "tmp/fake-video.mp4"
	tests := []struct {
		name   string
		args   []string
		getenv func(string) string
		want   string
	}{
		{name: "nothing given, as in make dev", args: nil, getenv: func(string) string { return "" }, want: sample},
		{name: "missing Runpod API key", args: bucket, getenv: without("RUNPOD_API_KEY"), want: sample},
		{name: "missing R2 bucket", args: nil, getenv: withKey, want: sample},
		{name: "missing R2 account", args: bucket, getenv: without("R2_ACCOUNT_ID"), want: sample},
		{name: "missing R2 key id", args: bucket, getenv: without("R2_ACCESS_KEY_ID"), want: sample},
		{name: "missing R2 secret", args: bucket, getenv: without("R2_SECRET_ACCESS_KEY"), want: sample},
		{name: "fake video given with the bucket and every secret", args: append([]string{"-fake-video", "/tmp/clip.mp4"}, bucket...), getenv: withKey, want: "/tmp/clip.mp4"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := ParseArgs(tt.args, tt.getenv, io.Discard)

			if err != nil || got.FakeVideo != tt.want || got.RunpodAPIKey != "" || got.R2.Secret != "" {
				t.Errorf("ParseArgs(%q) = %+v, %v; want FakeVideo %q and no secrets", tt.args, got, err, tt.want)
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
		{name: "empty ffprobe path", args: []string{"-ffprobe", ""}, getenv: withKey},
		{name: "empty db path", args: []string{"-db", ""}, getenv: withKey},
		{name: "unknown level", args: []string{"-log-level", "verbose"}, getenv: withKey},
		{name: "port too small", args: []string{"-port", "0"}, getenv: withKey},
		{name: "port too large", args: []string{"-port", "70000"}, getenv: withKey},
		{name: "extra argument", args: []string{"extra"}, getenv: withKey},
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
