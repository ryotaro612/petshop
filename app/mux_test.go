package app

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNewMux(t *testing.T) {
	t.Parallel()
	mux := NewMux(t.Context(), "", nil)

	tests := []struct {
		name            string
		method          string
		path            string
		wantStatus      int
		wantContentType string
	}{
		{name: "serves /static/ with the prefix removed", method: http.MethodGet, path: "/static/app.css", wantStatus: http.StatusOK, wantContentType: "text/css"},
		{name: "serves the sessions page at /", method: http.MethodGet, path: "/", wantStatus: http.StatusOK, wantContentType: "text/html"},
		{name: "serves step 1 for a new session", method: http.MethodGet, path: "/sessions/new", wantStatus: http.StatusOK, wantContentType: "text/html"},
		{name: "no longer serves the history page", method: http.MethodGet, path: "/history", wantStatus: http.StatusNotFound},
		{name: "serves the balance page", method: http.MethodGet, path: "/balance", wantStatus: http.StatusOK, wantContentType: "text/html"},
		{name: "serves the health check", method: http.MethodGet, path: "/v1/health", wantStatus: http.StatusOK, wantContentType: "application/json"},
		{name: "serves the balance fragment", method: http.MethodGet, path: "/balance/amount", wantStatus: http.StatusOK, wantContentType: "text/event-stream"},
		{name: "does not route other paths to the sessions page", method: http.MethodGet, path: "/nope", wantStatus: http.StatusNotFound},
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

func TestWithLifetime(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		cancel func(app context.CancelFunc, req context.CancelFunc)
	}{
		{name: "ends the request's context when the app's context ends", cancel: func(app, _ context.CancelFunc) { app() }},
		{name: "ends the request's context when the request ends", cancel: func(_, req context.CancelFunc) { req() }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			appCtx, cancelApp := context.WithCancel(t.Context())
			defer cancelApp()
			reqCtx, cancelReq := context.WithCancel(t.Context())
			defer cancelReq()
			started := make(chan struct{})
			done := make(chan error)
			h := withLifetime(appCtx, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				close(started)
				<-r.Context().Done()
				done <- r.Context().Err()
			}))
			go h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil).WithContext(reqCtx))
			<-started
			tt.cancel(cancelApp, cancelReq)
			select {
			case err := <-done:
				if !errors.Is(err, context.Canceled) {
					t.Errorf("err = %v, want context.Canceled", err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("the handler's context did not end")
			}
		})
	}
}
