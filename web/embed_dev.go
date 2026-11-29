//go:build dev

package web

import (
	"io/fs"
	"os"
)

// FS reads web/ from disk so template and static file edits show up on reload
// without rebuilding the Go binary. `make dev` runs the server from the repo root.
func FS() fs.FS { return os.DirFS("web") }

const Dev = true
