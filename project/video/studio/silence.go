package studio

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// silence returns the MP4 data without its audio track, copying the picture
// as it is. WAN 2.5 always generates sound and takes no input that turns it
// off (https://docs.runpod.io/public-endpoints/models/wan-2-5), and a video
// without a track makes the browser's player drop its volume control.
func silence(ctx context.Context, ffmpeg string, data []byte) ([]byte, error) {
	dir, err := os.MkdirTemp("", "petshop-video-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	in, out := filepath.Join(dir, "in.mp4"), filepath.Join(dir, "out.mp4")
	if err := os.WriteFile(in, data, 0o600); err != nil {
		return nil, err
	}
	if output, err := exec.CommandContext(ctx, ffmpeg, "-v", "error", "-i", in, "-c", "copy", "-an", out).CombinedOutput(); err != nil {
		return nil, fmt.Errorf("ffmpeg: %w: %s", err, output)
	}
	return os.ReadFile(out)
}
