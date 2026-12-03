package app

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"reflect"
	"testing"
)

func TestNewLogger(t *testing.T) {
	t.Parallel()
	type record struct {
		level slog.Level
		msg   string
		args  []any
	}
	tests := []struct {
		name  string
		level slog.Level
		log   []record
		want  []map[string]any // each output line without "time"
	}{
		{
			name:  "drops records below the level",
			level: slog.LevelWarn,
			log:   []record{{level: slog.LevelInfo, msg: "dropped"}},
			want:  nil,
		},
		{
			name:  "writes records at or above the level",
			level: slog.LevelWarn,
			log:   []record{{level: slog.LevelWarn, msg: "warn"}, {level: slog.LevelError, msg: "error"}},
			want:  []map[string]any{{"level": "WARN", "msg": "warn"}, {"level": "ERROR", "msg": "error"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var buf bytes.Buffer
			sut := NewLogger(&buf, tt.level)
			for _, r := range tt.log {
				sut.Log(context.Background(), r.level, r.msg, r.args...)
			}

			var got []map[string]any
			lines := bufio.NewScanner(&buf)
			for lines.Scan() {
				var line map[string]any
				if err := json.Unmarshal(lines.Bytes(), &line); err != nil {
					t.Fatalf("line is not JSON: %v\n%s", err, lines.Text())
				}
				delete(line, "time")
				got = append(got, line)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("NewLogger(%v) wrote %v, want %v", tt.level, got, tt.want)
			}
		})
	}
}
