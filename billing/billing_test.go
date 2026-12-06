package billing

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ryotaro612/petshop/runpod"
)

// fakeRunpod answers GET /v2/billing/balance with status and body, and
// rejects requests without the expected key.
func fakeRunpod(t *testing.T, status int, body string) runpod.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/billing/balance" || r.Header.Get("Authorization") != "Bearer test-key" {
			http.Error(w, "unexpected request", http.StatusBadRequest)
			return
		}
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	client := runpod.New("test-key", server.Client())
	client.BaseURL = server.URL
	return client
}

// unreachable is a client whose server has stopped listening.
func unreachable(t *testing.T) runpod.Client {
	t.Helper()
	server := httptest.NewServer(http.NotFoundHandler())
	client := runpod.New("test-key", server.Client())
	client.BaseURL = server.URL
	server.Close()
	return client
}

func TestBalanceHandler(t *testing.T) {
	t.Parallel()
	refusal := func(status int) func(t *testing.T) runpod.Client {
		return func(t *testing.T) runpod.Client { return fakeRunpod(t, status, `{"error": "refused"}`) }
	}
	tests := []struct {
		name   string
		client func(t *testing.T) runpod.Client
		want   []string // in this order
	}{
		{name: "shows the amount", client: func(t *testing.T) runpod.Client {
			return fakeRunpod(t, http.StatusOK, `{"balanceAmount": 42.18, "billingMode": "PREPAID"}`)
		}, want: []string{`id="balance"`, "$42.18"}},
		{name: "401: the key was not accepted", client: refusal(http.StatusUnauthorized),
			want: []string{`kind="error"`, "Balance unavailable", "did not accept the API key", "RUNPOD_API_KEY"}},
		{name: "403: the key cannot read billing", client: refusal(http.StatusForbidden),
			want: []string{`kind="error"`, "Balance unavailable", "billing:read"}},
		{name: "429: too many requests", client: refusal(http.StatusTooManyRequests),
			want: []string{`kind="error"`, "Balance unavailable", "Wait a minute"}},
		{name: "5xx: Runpod's own failure", client: refusal(http.StatusServiceUnavailable),
			want: []string{`kind="error"`, "Balance unavailable", "Runpod is having trouble"}},
		{name: "another status is unexpected", client: refusal(http.StatusNotFound),
			want: []string{`kind="error"`, "Balance unavailable", "unexpected response"}},
		{name: "a body that is not JSON is unexpected", client: func(t *testing.T) runpod.Client { return fakeRunpod(t, http.StatusOK, "not json") },
			want: []string{`kind="error"`, "Balance unavailable", "unexpected response"}},
		{name: "no connection", client: unreachable,
			want: []string{`kind="error"`, "Balance unavailable", "Could not reach Runpod"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/balance/amount", nil).WithContext(t.Context())
			sut := NewBalanceHandler(tt.client(t))

			sut.ServeHTTP(rec, req)

			if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/event-stream") {
				t.Errorf("GET /balance/amount: Content-Type = %q, want Datastar's text/event-stream", got)
			}
			body := rec.Body.String()
			rest := body
			for _, w := range tt.want {
				i := strings.Index(rest, w)
				if i < 0 {
					// Keep going: report every missing piece, searching on from the last match.
					t.Errorf("GET /balance/amount: body is missing %q after the previous match:\n%s", w, body)
					continue
				}
				rest = rest[i+len(w):]
			}
		})
	}
}
