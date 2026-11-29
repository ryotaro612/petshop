// Package app serves the pages and the Datastar endpoints. Domain logic lives
// here in Go; the RunPod API key is read from the environment on the server
// and never sent to the browser.
package app

import (
	"html/template"
	"io/fs"
	"log"
	"net/http"

	"github.com/starfederation/datastar-go/datastar"
)

// Handler returns the whole app. files holds templates/ and static/;
// with reload set, templates are parsed on every request (dev builds).
func Handler(files fs.FS, reload bool, version string) http.Handler {
	pages := func() (*template.Template, error) {
		return template.ParseFS(files, "templates/*.html")
	}
	cached, err := pages()
	if err != nil {
		log.Fatal(err)
	}
	if reload {
		cached = nil
	}

	static, err := fs.Sub(files, "static")
	if err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static)))

	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		t := cached
		if t == nil {
			var err error
			if t, err = pages(); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
		}
		if err := t.ExecuteTemplate(w, "index.html", nil); err != nil {
			log.Print(err)
		}
	})

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		sse := datastar.NewSSE(w, r)
		html := `<p id="health" class="spectrum-Body spectrum-Body--sizeM">Go: ok（version ` + template.HTMLEscapeString(version) + `）</p>`
		if err := sse.PatchElements(html); err != nil {
			log.Print(err)
		}
	})

	return mux
}
