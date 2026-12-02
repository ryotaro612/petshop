package app

import (
	"net/http"

	"github.com/a-h/templ"
)

// NewVideoPageHandler serves the page for generating videos from text.
func NewVideoPageHandler() http.Handler {
	return newPageHandler("/", "Video Generation", videoBody())
}

// NewHistoryPageHandler serves the page listing generated videos.
func NewHistoryPageHandler() http.Handler {
	return newPageHandler("/history", "History", historyBody())
}

// NewBillingPageHandler serves the page for Runpod billing information.
func NewBillingPageHandler() http.Handler {
	return newPageHandler("/billing", "Billing", billingBody())
}

// newPageHandler answers a normal request (first load, reload, new tab) with
// the whole layout, and Datastar's navigation request with only the parts that
// change between pages.
func newPageHandler(path, title string, body templ.Component) http.Handler {
	full := templ.Handler(layout(path, title, body))
	partial := templ.Handler(content(title, body))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Datastar-Request") == "true" {
			partial.ServeHTTP(w, r)
			return
		}
		full.ServeHTTP(w, r)
	})
}
