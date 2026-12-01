package app

import (
	"net/http"

	"github.com/a-h/templ"
)

// NewPageHandler renders the main page.
func NewPageHandler() http.Handler {
	return templ.Handler(page())
}
