package layout

import (
	"net/http"

	"github.com/a-h/templ"
	"github.com/starfederation/datastar-go/datastar"
)

// Serve answers a normal request (first load, reload, new tab) with the whole
// Page, and Datastar's navigation request with only the parts that change
// between pages.
func Serve(w http.ResponseWriter, r *http.Request, path, title string, body templ.Component) {
	if IsDatastarRequest(r) {
		datastar.NewSSE(w, r).PatchElementTempl(Content(title, body))
		return
	}
	templ.Handler(Page(path, title, body)).ServeHTTP(w, r)
}

// IsDatastarRequest reports whether r was sent by Datastar in the browser, as
// opposed to a page load, so it must be answered through the event stream.
func IsDatastarRequest(r *http.Request) bool {
	return r.Header.Get("Datastar-Request") == "true"
}

// Navigate is the Datastar expression that shows href without reloading:
// it marks the sidebar entry, pushes the URL and requests the page's content.
func Navigate(href string) string {
	return "$path = '" + href + "'; history.pushState(null, '', $path); @get($path)"
}
