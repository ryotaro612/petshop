package errorpage

import (
	"log/slog"
	"net/http"

	"github.com/a-h/templ"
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
			"Nothing is at this address. The link may be wrong, or the session was deleted.")
	case http.StatusMethodNotAllowed:
		return "Method not allowed", clientErrorBody("Method not allowed",
			"This address does not accept that kind of request.")
	default:
		return "Request not accepted", clientErrorBody("Request not accepted",
			"The app could not accept the request as sent. Check the address and try again.")
	}
}

// Handler wraps mux: it answers the requests mux cannot route (404, or 405
// with the Allow header) and handler panics (500) by calling serve with the
// status, so the caller places the page in its own layout.
func Handler(mux *http.ServeMux, serve func(w http.ResponseWriter, r *http.Request, status int)) http.Handler {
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
			serve(w, r, http.StatusInternalServerError)
		}()
		// An empty pattern means no route applies (404, or 405 for another method);
		// the mux's own handler tells which, and the Allow header, via a probe.
		if h, pattern := mux.Handler(r); pattern == "" {
			probe := &statusProbe{header: http.Header{}, status: http.StatusOK}
			h.ServeHTTP(probe, r)
			if allow := probe.header.Get("Allow"); allow != "" {
				w.Header().Set("Allow", allow)
			}
			serve(w, r, probe.status)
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
