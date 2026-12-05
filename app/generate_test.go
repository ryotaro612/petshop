package app

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestNewEstimateHandler(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		signals      string
		wantDuration string
		wantPrice    string
	}{
		{name: "keeps a valid number", signals: `{"model": "wan-2-5", "duration": 4}`, wantDuration: "4", wantPrice: "$0.40"},
		{name: "accepts the string a select binds", signals: `{"model": "wan-2-5", "duration": "8"}`, wantDuration: "8", wantPrice: "$0.80"},
		{name: "falls back to the shortest allowed duration", signals: `{"model": "wan-2-5", "duration": 2}`, wantDuration: "3", wantPrice: "$0.30"},
		{name: "falls back to the first model", signals: `{"model": "unknown", "duration": 4}`, wantDuration: "4", wantPrice: "$0.40"},
		{name: "survives missing signals", signals: ``, wantDuration: "3", wantPrice: "$0.30"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			req := httptest.NewRequest(http.MethodGet, "/generate/estimate?datastar="+url.QueryEscape(tt.signals), nil).WithContext(t.Context())
			rec := httptest.NewRecorder()
			sut := NewEstimateHandler()

			sut.ServeHTTP(rec, req)

			body := rec.Body.String()
			for _, want := range []string{`id="estimate"`, `data-signals:duration="` + tt.wantDuration + `"`, `value="` + tt.wantDuration + `" selected`, "Estimated cost: " + tt.wantPrice} {
				if !strings.Contains(body, want) {
					t.Errorf("GET /generate/estimate with %s: body is missing %q:\n%s", tt.signals, want, body)
				}
			}
		})
	}
}
