//go:build !dev

// Package web holds the HTML templates and the static files the server sends
// to the browser. Release builds embed them; see embed_dev.go for dev builds.
package web

import (
	"embed"
	"io/fs"
)

//go:embed templates static
var files embed.FS

// FS returns templates/ and static/.
func FS() fs.FS { return files }

// Dev reports whether templates should be re-read on every request.
const Dev = false
