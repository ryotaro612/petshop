package app

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewMux(t *testing.T) {
	t.Parallel()
	// Each stub writes its name and, for static, the path it received.
	stub := func(name string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			io.WriteString(w, name+" "+r.URL.Path)
		})
	}
	mux := NewMux(stub("static"), stub("video"), stub("billing"), stub("health"))

	tests := []struct {
		name       string
		method     string
		path       string
		wantStatus int
		wantBody   string
	}{
		{name: "routes /static/ with the prefix removed", method: http.MethodGet, path: "/static/carbon.js", wantStatus: http.StatusOK, wantBody: "static carbon.js"},
		{name: "routes / to the video page", method: http.MethodGet, path: "/", wantStatus: http.StatusOK, wantBody: "video /"},
		{name: "routes /billing", method: http.MethodGet, path: "/billing", wantStatus: http.StatusOK, wantBody: "billing /billing"},
		{name: "routes /v1/health", method: http.MethodGet, path: "/v1/health", wantStatus: http.StatusOK, wantBody: "health /v1/health"},
		{name: "does not route other paths to the page", method: http.MethodGet, path: "/nope", wantStatus: http.StatusNotFound},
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
			if tt.wantBody != "" && rec.Body.String() != tt.wantBody {
				t.Errorf("body = %q, want %q", rec.Body.String(), tt.wantBody)
			}
		})
	}
}
