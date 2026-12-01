package main

import (
	"io"
	"log/slog"
	"testing"
)

func TestParseArgs(t *testing.T) {
	tests := []struct {
		args    []string
		want    config
		wantErr bool
	}{
		{args: nil, want: config{logLevel: slog.LevelInfo, port: 8790}},
		{args: []string{"-log-level", "debug", "-port", "9000"}, want: config{logLevel: slog.LevelDebug, port: 9000}},
		{args: []string{"-log-level=WARN"}, want: config{logLevel: slog.LevelWarn, port: 8790}},
		{args: []string{"-log-level", "verbose"}, wantErr: true},
		{args: []string{"-port", "0"}, wantErr: true},
		{args: []string{"-port", "70000"}, wantErr: true},
		{args: []string{"extra"}, wantErr: true},
	}
	for _, tt := range tests {
		got, err := parseArgs(tt.args, io.Discard)
		if (err != nil) != tt.wantErr {
			t.Errorf("parseArgs(%q) error = %v, wantErr %v", tt.args, err, tt.wantErr)
			continue
		}
		if !tt.wantErr && got != tt.want {
			t.Errorf("parseArgs(%q) = %+v, want %+v", tt.args, got, tt.want)
		}
	}
}
