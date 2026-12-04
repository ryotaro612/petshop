package app

import (
	"net/http"

	"github.com/a-h/templ"
	"github.com/ryotaro612/petshop/billing"
	"github.com/ryotaro612/petshop/layout"
)

// NewBalancePageHandler serves the page showing the Runpod balance.
func NewBalancePageHandler() http.Handler {
	return newPageHandler("/balance", "Balance", billing.Body())
}

// newPageHandler serves a page whose body does not depend on the request.
func newPageHandler(path, title string, body templ.Component) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		layout.Serve(w, r, path, title, body)
	})
}
