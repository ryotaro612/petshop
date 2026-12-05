package retouch

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// Rembg runs the rembg command, which removes an image's background.
type Rembg struct {
	path string
}

// NewRembg returns a Rembg that runs the command at path.
func NewRembg(path string) Rembg {
	return Rembg{path: path}
}

// RemoveBackground runs rembg on data and returns the PNG it writes, with
// the background transparent.
func (r Rembg) RemoveBackground(ctx context.Context, data []byte) ([]byte, error) {
	dir, err := os.MkdirTemp("", "petshop-rembg-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	in, out := filepath.Join(dir, "in"), filepath.Join(dir, "out.png")
	if err := os.WriteFile(in, data, 0o600); err != nil {
		return nil, err
	}
	if output, err := exec.CommandContext(ctx, r.path, "i", in, out).CombinedOutput(); err != nil {
		return nil, fmt.Errorf("rembg: %w: %s", err, output)
	}
	return os.ReadFile(out)
}
