package app

import (
	"io"
	"log/slog"
)

// NewLogger returns a logger that writes JSON lines to w, dropping records
// below level.
func NewLogger(w io.Writer, level slog.Level) *slog.Logger {
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level}))
}
