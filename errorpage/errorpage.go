package errorpage

import (
	"log/slog"
	"net/http"

	"github.com/a-h/templ"
	"github.com/ryotaro612/petshop/layout"
	"github.com/starfederation/datastar-go/datastar"
)

// Page returns the title and body for an error status: the 5xx page for
// server errors, and the 4xx page, worded for the status, otherwise.
func Page(status int) (string, templ.Component) {
	if status >= 500 {
		return "Something went wrong", serverErrorBody()
	}
	switch status {
	case http.StatusNotFound:
		return "Page not found", clientErrorBody("Page not found",
			"There is nothing at this address. The link may be wrong, or the project may have been deleted.")
	case http.StatusMethodNotAllowed:
		return "Method not allowed", clientErrorBody("Method not allowed",
			"This address does not accept that kind of request.")
	default:
		return "Request not accepted", clientErrorBody("Request not accepted",
			"The app could not accept the request as sent. Check the address and try again.")
	}
}

// Serve answers with the error page for status. A normal request gets the
// whole layout with the status code. A Datastar request gets the page in
// #main through the event stream, with status 200, because Datastar applies
// only successful responses.
func Serve(w http.ResponseWriter, r *http.Request, status int) {
	title, body := Page(status)
	if layout.IsDatastarRequest(r) {
		datastar.NewSSE(w, r).PatchElementTempl(layout.Content(title, body))
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	layout.Page(r.URL.Path, title, body).Render(r.Context(), w)
}

// Handler wraps mux: it answers the requests mux cannot route (404, or 405
// with the Allow header) and handler panics (500) with the error pages.
func Handler(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			v := recover()
			if v == nil {
				return
			}
			if v == http.ErrAbortHandler {
				panic(v)
			}
			slog.Error("handler panicked", "panic", v, "method", r.Method, "path", r.URL.Path)
			Serve(w, r, http.StatusInternalServerError)
		}()
		// An empty pattern means no route applies (404, or 405 for another method);
		// the mux's own handler tells which, and the Allow header, via a probe.
		if h, pattern := mux.Handler(r); pattern == "" {
			probe := &statusProbe{header: http.Header{}, status: http.StatusOK}
			h.ServeHTTP(probe, r)
			if allow := probe.header.Get("Allow"); allow != "" {
				w.Header().Set("Allow", allow)
			}
			Serve(w, r, probe.status)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// statusProbe records the status and headers a handler sets, and discards
// its body.
type statusProbe struct {
	header http.Header
	status int
}

func (p *statusProbe) Header() http.Header         { return p.header }
func (p *statusProbe) Write(b []byte) (int, error) { return len(b), nil }
func (p *statusProbe) WriteHeader(status int)      { p.status = status }
