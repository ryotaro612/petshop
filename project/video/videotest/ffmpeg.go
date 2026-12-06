package videotest

import (
	"os"
	"path/filepath"
	"testing"
)

// FFmpeg returns the path of a stand-in for the ffmpeg command, a script
// that writes output to its last argument, as ffmpeg writes a video without
// its sound there.
func FFmpeg(t *testing.T, output []byte) string {
	t.Helper()
	dir := t.TempDir()
	file := filepath.Join(dir, "output.mp4")
	if err := os.WriteFile(file, output, 0o600); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(dir, "ffmpeg")
	if err := os.WriteFile(script, []byte("#!/bin/bash\ncp '"+file+"' \"${@: -1}\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return script
}
