package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNewMux(t *testing.T) {
	t.Parallel()
	mux := NewMux("", nil)

	tests := []struct {
		name            string
		method          string
		path            string
		wantStatus      int
		wantContentType string
	}{
		{name: "serves /static/ with the prefix removed", method: http.MethodGet, path: "/static/app.css", wantStatus: http.StatusOK, wantContentType: "text/css"},
		{name: "serves the video page at /", method: http.MethodGet, path: "/", wantStatus: http.StatusOK, wantContentType: "text/html"},
		{name: "serves the history page", method: http.MethodGet, path: "/history", wantStatus: http.StatusOK, wantContentType: "text/html"},
		{name: "serves the billing page", method: http.MethodGet, path: "/billing", wantStatus: http.StatusOK, wantContentType: "text/html"},
		{name: "serves the health check", method: http.MethodGet, path: "/v1/health", wantStatus: http.StatusOK, wantContentType: "application/json"},
		{name: "serves the balance fragment", method: http.MethodGet, path: "/billing/balance", wantStatus: http.StatusOK, wantContentType: "text/html"},
		{name: "serves the usage fragment", method: http.MethodGet, path: "/billing/usage", wantStatus: http.StatusOK, wantContentType: "text/html"},
		{name: "does not route other paths to the video page", method: http.MethodGet, path: "/nope", wantStatus: http.StatusNotFound},
		{name: "rejects methods other than GET", method: http.MethodPost, path: "/v1/health", wantStatus: http.StatusMethodNotAllowed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(tt.method, tt.path, nil))
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, tt.wantContentType) {
				t.Errorf("Content-Type = %q, want %q", got, tt.wantContentType)
			}
		})
	}
}
