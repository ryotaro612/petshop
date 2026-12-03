package errorpage

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

// servePage stands in for the app's error page, writing only the status.
func servePage(w http.ResponseWriter, _ *http.Request, status int) {
	w.WriteHeader(status)
	w.Write([]byte("served: " + strconv.Itoa(status)))
}

func TestPage(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		status    int
		wantTitle string
		want      string
	}{
		{name: "404 says the page is missing", status: http.StatusNotFound, wantTitle: "Page not found", want: "the session was deleted"},
		{name: "405 says the method is not accepted", status: http.StatusMethodNotAllowed, wantTitle: "Method not allowed", want: "does not accept that kind of request"},
		{name: "5xx says the app failed", status: http.StatusInternalServerError, wantTitle: "Something went wrong", want: "the details are in the server log"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			title, body := Page(tt.status)
			var html strings.Builder
			if err := body.Render(t.Context(), &html); err != nil {
				t.Fatal(err)
			}
			if title != tt.wantTitle || !strings.Contains(html.String(), tt.want) || !strings.Contains(html.String(), "Back to Video Generation") {
				t.Errorf("Page(%d) = %q,\n%s\nwant title %q and %q with the link back", tt.status, title, html.String(), tt.wantTitle, tt.want)
			}
		})
	}
}

func TestHandler(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /known", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("routed")) })
	tests := []struct {
		name       string
		method     string
		path       string
		wantStatus int
		wantBody   string
		wantAllow  string
	}{
		{name: "passes a routed request to the mux", method: http.MethodGet, path: "/known", wantStatus: http.StatusOK, wantBody: "routed"},
		{name: "serves 404 for an unknown path", method: http.MethodGet, path: "/nope", wantStatus: http.StatusNotFound, wantBody: "served: 404"},
		{name: "serves 405 with Allow for a wrong method", method: http.MethodPost, path: "/known", wantStatus: http.StatusMethodNotAllowed, wantBody: "served: 405", wantAllow: "GET, HEAD"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rec := httptest.NewRecorder()
			Handler(mux, servePage).ServeHTTP(rec, httptest.NewRequest(tt.method, tt.path, nil).WithContext(t.Context()))
			if rec.Code != tt.wantStatus || rec.Body.String() != tt.wantBody || rec.Header().Get("Allow") != tt.wantAllow {
				t.Errorf("got %d %q Allow=%q, want %d %q Allow=%q", rec.Code, rec.Body.String(), rec.Header().Get("Allow"), tt.wantStatus, tt.wantBody, tt.wantAllow)
			}
		})
	}
}

func TestErrorPageOnPanic(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /boom", func(http.ResponseWriter, *http.Request) { panic("boom") })
	rec := httptest.NewRecorder()
	Handler(mux, servePage).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/boom", nil).WithContext(t.Context()))
	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "served: 500") {
		t.Errorf("status = %d, body:\n%s\nwant the 5xx page", rec.Code, rec.Body.String())
	}
}
