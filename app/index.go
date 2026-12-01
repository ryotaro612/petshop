package app

import (
	"net/http"

	"github.com/a-h/templ"
)

// NewVideoPageHandler renders the page for generating videos from text.
func NewVideoPageHandler() http.Handler {
	return templ.Handler(videoPage())
}

// NewBillingPageHandler renders the page for Runpod billing information.
func NewBillingPageHandler() http.Handler {
	return templ.Handler(billingPage())
}
