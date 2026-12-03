package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewHealthHandler(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()
	sut := NewHealthHandler()
	sut.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/health", nil))

	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("GET /v1/health: Content-Type = %q, want application/json", got)
	}
	var got Health
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("GET /v1/health: body is not JSON: %v\n%s", err, rec.Body.String())
	}
	if want := (Health{Status: "ok"}); got != want {
		t.Errorf("GET /v1/health: body = %+v, want %+v", got, want)
	}
}
