package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ryotaro612/petshop/runpod"
)

// fakeRunpod answers the two billing calls like Runpod's API, and rejects
// requests without the expected key.
func fakeRunpod(t *testing.T, status int) runpod.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-key" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if status != http.StatusOK {
			http.Error(w, "forbidden", status)
			return
		}
		switch r.URL.Path {
		case "/v2/billing/balance":
			w.Write([]byte(`{"balanceAmount": 42.18, "billingMode": "PREPAID"}`))
		case "/v2/billing/endpoints":
			w.Write([]byte(`{"records": [
				{"startTime": "2026-11-30T00:00:00Z", "endTime": "2026-12-01T00:00:00Z", "totalAmount": 0.3},
				{"startTime": "2026-12-01T00:00:00Z", "endTime": "2026-12-02T00:00:00Z", "totalAmount": 1.25}
			], "metadata": {}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	client := runpod.New("test-key")
	client.BaseURL = server.URL
	return client
}

func TestBillingHandlers(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		handler  func(runpod.Client) http.Handler
		client   func(t *testing.T) runpod.Client
		want     []string // in this order
		wantNone []string
	}{
		{
			name:    "balance: asks for the key when none is set",
			handler: NewBalanceHandler,
			client:  func(t *testing.T) runpod.Client { return runpod.New("") },
			want:    []string{`id="billing-balance"`, "Set RUNPOD_API_KEY", "to see the balance"},
		},
		{
			name:     "balance: reports that Runpod refused the request",
			handler:  NewBalanceHandler,
			client:   func(t *testing.T) runpod.Client { return fakeRunpod(t, http.StatusForbidden) },
			want:     []string{`id="billing-balance"`, "Could not load the balance from Runpod."},
			wantNone: []string{"$"},
		},
		{
			name:    "balance: shows the amount and the billing mode",
			handler: NewBalanceHandler,
			client:  func(t *testing.T) runpod.Client { return fakeRunpod(t, http.StatusOK) },
			want:    []string{`id="billing-balance"`, "$42.18", "Prepaid"},
		},
		{
			name:    "usage: asks for the key when none is set",
			handler: NewUsageHandler,
			client:  func(t *testing.T) runpod.Client { return runpod.New("") },
			want:    []string{`id="billing-usage"`, "Set RUNPOD_API_KEY", "to see the spending"},
		},
		{
			name:     "usage: reports that Runpod refused the request",
			handler:  NewUsageHandler,
			client:   func(t *testing.T) runpod.Client { return fakeRunpod(t, http.StatusForbidden) },
			want:     []string{`id="billing-usage"`, "Could not load the spending from Runpod."},
			wantNone: []string{"$"},
		},
		{
			name:    "usage: shows the total and the days, newest first",
			handler: NewUsageHandler,
			client:  func(t *testing.T) runpod.Client { return fakeRunpod(t, http.StatusOK) },
			want:    []string{`id="billing-usage"`, "Total: $1.55", "2026-12-01", "$1.25", "2026-11-30", "$0.30"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rec := httptest.NewRecorder()
			tt.handler(tt.client(t)).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil).WithContext(t.Context()))
			if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
				t.Errorf("Content-Type = %q, want text/html", got)
			}
			body := rec.Body.String()
			rest := body
			for _, w := range tt.want {
				i := strings.Index(rest, w)
				if i < 0 {
					t.Fatalf("body is missing %q after the previous match:\n%s", w, body)
				}
				rest = rest[i+len(w):]
			}
			for _, w := range tt.wantNone {
				if strings.Contains(body, w) {
					t.Errorf("body contains %q:\n%s", w, body)
				}
			}
		})
	}
}
