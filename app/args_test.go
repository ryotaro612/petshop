package app

import (
	"io"
	"log/slog"
	"testing"
)

func TestParseArgs(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		args    []string
		noKey   bool
		want    Config
		wantErr bool
	}{
		{name: "defaults", args: nil, want: Config{LogLevel: slog.LevelInfo, Port: 8790, DBPath: "petshop.sqlite", RembgPath: ".venv/bin/rembg", FFmpegPath: "ffmpeg", RunpodAPIKey: "test-key"}},
		{name: "both flags", args: []string{"-log-level", "debug", "-port", "9000"}, want: Config{LogLevel: slog.LevelDebug, Port: 9000, DBPath: "petshop.sqlite", RembgPath: ".venv/bin/rembg", FFmpegPath: "ffmpeg", RunpodAPIKey: "test-key"}},
		{name: "level is case-insensitive", args: []string{"-log-level=WARN"}, want: Config{LogLevel: slog.LevelWarn, Port: 8790, DBPath: "petshop.sqlite", RembgPath: ".venv/bin/rembg", FFmpegPath: "ffmpeg", RunpodAPIKey: "test-key"}},
		{name: "db path", args: []string{"-db", "/tmp/x.sqlite"}, want: Config{LogLevel: slog.LevelInfo, Port: 8790, DBPath: "/tmp/x.sqlite", RembgPath: ".venv/bin/rembg", FFmpegPath: "ffmpeg", RunpodAPIKey: "test-key"}},
		{name: "rembg path", args: []string{"-rembg", "/opt/rembg/bin/rembg"}, want: Config{LogLevel: slog.LevelInfo, Port: 8790, DBPath: "petshop.sqlite", RembgPath: "/opt/rembg/bin/rembg", FFmpegPath: "ffmpeg", RunpodAPIKey: "test-key"}},
		{name: "empty rembg path", args: []string{"-rembg", ""}, wantErr: true},
		{name: "ffmpeg path", args: []string{"-ffmpeg", "/opt/homebrew/bin/ffmpeg"}, want: Config{LogLevel: slog.LevelInfo, Port: 8790, DBPath: "petshop.sqlite", RembgPath: ".venv/bin/rembg", FFmpegPath: "/opt/homebrew/bin/ffmpeg", RunpodAPIKey: "test-key"}},
		{name: "empty ffmpeg path", args: []string{"-ffmpeg", ""}, wantErr: true},
		{name: "empty db path", args: []string{"-db", ""}, wantErr: true},
		{name: "unknown level", args: []string{"-log-level", "verbose"}, wantErr: true},
		{name: "port too small", args: []string{"-port", "0"}, wantErr: true},
		{name: "port too large", args: []string{"-port", "70000"}, wantErr: true},
		{name: "extra argument", args: []string{"extra"}, wantErr: true},
		{name: "missing Runpod API key", noKey: true, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			getenv := func(name string) string {
				if name == "RUNPOD_API_KEY" && !tt.noKey {
					return "test-key"
				}
				return ""
			}
			got, err := ParseArgs(tt.args, getenv, io.Discard)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParseArgs(%q) error = %v, wantErr %v", tt.args, err, tt.wantErr)
			}
			if !tt.wantErr && got != tt.want {
				t.Errorf("ParseArgs(%q) = %+v, want %+v", tt.args, got, tt.want)
			}
		})
	}
}
