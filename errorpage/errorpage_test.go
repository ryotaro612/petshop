package errorpage

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPage(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		status    int
		wantTitle string
		want      string
	}{
		{name: "404 says the page is missing", status: http.StatusNotFound, wantTitle: "Page not found", want: "the project may have been deleted"},
		{name: "405 says the method is not accepted", status: http.StatusMethodNotAllowed, wantTitle: "Method not allowed", want: "does not accept that kind of request"},
		{name: "5xx says the app failed", status: http.StatusInternalServerError, wantTitle: "Something went wrong", want: "The details are in the app's log"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			title, body := Page(tt.status)
			var html strings.Builder
			if err := body.Render(t.Context(), &html); err != nil {
				t.Fatal(err)
			}
			if title != tt.wantTitle || !strings.Contains(html.String(), tt.want) || !strings.Contains(html.String(), "Back to Projects") {
				t.Errorf("Page(%d) = %q,\n%s\nwant title %q and %q with the link back", tt.status, title, html.String(), tt.wantTitle, tt.want)
			}
		})
	}
}

func TestServe(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		datastar   bool
		wantStatus int
		want       []string
	}{
		{name: "a page load gets the whole layout with the status", wantStatus: http.StatusNotFound,
			want: []string{"<!doctype html>", "<title id=\"title\">Page not found | Petshop</title>", "Page not found"}},
		{name: "a Datastar request gets #main with 200, which Datastar applies", datastar: true, wantStatus: http.StatusOK,
			want: []string{"event: datastar-patch-elements", `id="main"`, "Page not found"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			req := httptest.NewRequest(http.MethodGet, "/nope", nil).WithContext(t.Context())
			if tt.datastar {
				req.Header.Set("Datastar-Request", "true")
			}
			rec := httptest.NewRecorder()
			Serve(rec, req, http.StatusNotFound)
			if rec.Code != tt.wantStatus {
				t.Errorf("Serve(404) with datastar=%v: status = %d, want %d", tt.datastar, rec.Code, tt.wantStatus)
			}
			for _, want := range tt.want {
				if !strings.Contains(rec.Body.String(), want) {
					t.Errorf("Serve(404) with datastar=%v: body is missing %q:\n%s", tt.datastar, want, rec.Body.String())
				}
			}
		})
	}
}

func TestHandler(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /known", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("routed")) })
	mux.HandleFunc("GET /boom", func(http.ResponseWriter, *http.Request) { panic("boom") })
	tests := []struct {
		name       string
		method     string
		path       string
		wantStatus int
		want       string
		wantAllow  string
	}{
		{name: "passes a routed request to the mux", method: http.MethodGet, path: "/known", wantStatus: http.StatusOK, want: "routed"},
		{name: "serves the 404 page for an unknown path", method: http.MethodGet, path: "/nope", wantStatus: http.StatusNotFound, want: "Page not found"},
		{name: "serves the 405 page with Allow for a wrong method", method: http.MethodPost, path: "/known", wantStatus: http.StatusMethodNotAllowed, want: "Method not allowed", wantAllow: "GET, HEAD"},
		{name: "serves the 5xx page when a handler panics", method: http.MethodGet, path: "/boom", wantStatus: http.StatusInternalServerError, want: "Something went wrong"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rec := httptest.NewRecorder()
			sut := Handler(mux)
			sut.ServeHTTP(rec, httptest.NewRequest(tt.method, tt.path, nil).WithContext(t.Context()))
			if rec.Code != tt.wantStatus || !strings.Contains(rec.Body.String(), tt.want) || rec.Header().Get("Allow") != tt.wantAllow {
				t.Errorf("Handler: %s %s = %d Allow=%q, body:\n%s\nwant %d with %q, Allow=%q", tt.method, tt.path, rec.Code, rec.Header().Get("Allow"), rec.Body.String(), tt.wantStatus, tt.want, tt.wantAllow)
			}
		})
	}
}
