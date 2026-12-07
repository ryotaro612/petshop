package app

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ryotaro612/petshop/db/dbtest"
	"github.com/ryotaro612/petshop/project/video/videotest"
	"github.com/ryotaro612/petshop/runpod"
)

func TestNewMux(t *testing.T) {
	t.Parallel()
	// Runpod answers 404, so the balance fragment reports the failure offline.
	fake := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(fake.Close)
	client := runpod.New("test-key", fake.Client())
	client.BaseURL = fake.URL
	client.PublicURL = fake.URL
	sut := NewMux(client, videotest.NewUploader("https://r2.example"), dbtest.Open(t), slog.New(slog.DiscardHandler), "rembg", t.TempDir())

	tests := []struct {
		name            string
		method          string
		path            string
		wantStatus      int
		wantContentType string
	}{
		{name: "serves /static/ with the prefix removed", method: http.MethodGet, path: "/static/app.css", wantStatus: http.StatusOK, wantContentType: "text/css"},
		{name: "serves the projects page at /", method: http.MethodGet, path: "/", wantStatus: http.StatusOK, wantContentType: "text/html"},
		{name: "serves step 1 for a new project", method: http.MethodGet, path: "/projects/new", wantStatus: http.StatusOK, wantContentType: "text/html"},
		{name: "no longer serves the history page", method: http.MethodGet, path: "/history", wantStatus: http.StatusNotFound},
		{name: "serves the balance page", method: http.MethodGet, path: "/balance", wantStatus: http.StatusOK, wantContentType: "text/html"},
		{name: "serves the health check", method: http.MethodGet, path: "/v1/health", wantStatus: http.StatusOK, wantContentType: "application/json"},
		{name: "serves the balance fragment", method: http.MethodGet, path: "/balance/amount", wantStatus: http.StatusOK, wantContentType: "text/event-stream"},
		{name: "does not route other paths to the projects page", method: http.MethodGet, path: "/nope", wantStatus: http.StatusNotFound},
		{name: "rejects methods other than GET", method: http.MethodPost, path: "/v1/health", wantStatus: http.StatusMethodNotAllowed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rec := httptest.NewRecorder()
			sut.ServeHTTP(rec, httptest.NewRequest(tt.method, tt.path, nil))
			if rec.Code != tt.wantStatus {
				t.Errorf("%s %s = %d, want %d", tt.method, tt.path, rec.Code, tt.wantStatus)
			}
			if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, tt.wantContentType) {
				t.Errorf("%s %s: Content-Type = %q, want %q", tt.method, tt.path, got, tt.wantContentType)
			}
		})
	}
}
