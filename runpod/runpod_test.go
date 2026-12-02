package runpod

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

// newFake starts a fake Runpod API that answers every request with status and
// body, and records the last request it received.
func newFake(t *testing.T, status int, body string) (Client, *http.Request) {
	t.Helper()
	got := new(http.Request)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*got = *r.Clone(context.Background())
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	client := New("test-key")
	client.BaseURL = server.URL
	return client, got
}

func TestNew(t *testing.T) {
	t.Parallel()
	client := New("key")
	if client.BaseURL != "https://api.runpod.io" {
		t.Errorf("BaseURL = %q, want https://api.runpod.io", client.BaseURL)
	}
	if client.apiKey != "key" {
		t.Errorf("apiKey = %q, want key", client.apiKey)
	}
	if client.httpClient.Timeout <= 0 {
		t.Errorf("httpClient.Timeout = %v, want a timeout", client.httpClient.Timeout)
	}
}

func TestClientConfigured(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		apiKey string
		want   bool
	}{
		{name: "with a key", apiKey: "key", want: true},
		{name: "without a key", apiKey: "", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := New(tt.apiKey).Configured(); got != tt.want {
				t.Errorf("Configured() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestClientBalance(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		status  int
		body    string
		want    Balance
		wantErr string
	}{
		{
			name:   "decodes the balance",
			status: http.StatusOK,
			body:   `{"balanceAmount": 42.18, "billingMode": "PREPAID"}`,
			want:   Balance{Amount: 42.18, Mode: "PREPAID"},
		},
		{
			name:    "reports a status other than 200",
			status:  http.StatusForbidden,
			body:    `{"title": "Forbidden"}`,
			wantErr: "403 Forbidden",
		},
		{
			name:    "reports a body that is not JSON",
			status:  http.StatusOK,
			body:    `not json`,
			wantErr: "/v2/billing/balance",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			client, req := newFake(t, tt.status, tt.body)
			got, err := client.Balance(t.Context())
			checkRequest(t, req, "/v2/billing/balance")
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want one containing %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("Balance() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestClientEndpointSpending(t *testing.T) {
	t.Parallel()
	day := func(d int) time.Time { return time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC) }
	tests := []struct {
		name    string
		status  int
		body    string
		want    []Spending
		wantErr string
	}{
		{
			name:   "decodes the daily records",
			status: http.StatusOK,
			body: `{"records": [
				{"startTime": "2026-12-01T00:00:00Z", "endTime": "2026-12-02T00:00:00Z", "totalAmount": 0.3},
				{"startTime": "2026-12-02T00:00:00Z", "endTime": "2026-12-03T00:00:00Z", "totalAmount": 1.25}
			], "metadata": {"recordCount": 2}}`,
			want: []Spending{
				{Start: day(1), End: day(2), Amount: 0.3},
				{Start: day(2), End: day(3), Amount: 1.25},
			},
		},
		{
			name:   "returns no records for a period without spending",
			status: http.StatusOK,
			body:   `{"records": [], "metadata": {"recordCount": 0}}`,
			want:   []Spending{},
		},
		{
			name:    "reports a status other than 200",
			status:  http.StatusUnauthorized,
			body:    `{"title": "Unauthorized"}`,
			wantErr: "401 Unauthorized",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			client, req := newFake(t, tt.status, tt.body)
			got, err := client.EndpointSpending(t.Context())
			checkRequest(t, req, "/v2/billing/endpoints")
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want one containing %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("EndpointSpending() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestClientUnreachable(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.NotFoundHandler())
	client := New("test-key")
	client.BaseURL = server.URL
	server.Close() // nothing listens at BaseURL anymore
	if _, err := client.Balance(t.Context()); err == nil {
		t.Error("Balance() succeeded against a closed server, want an error")
	}
}

// checkRequest checks that the client sent a GET to path with the API key.
func checkRequest(t *testing.T, req *http.Request, path string) {
	t.Helper()
	if req.Method != http.MethodGet {
		t.Errorf("method = %q, want GET", req.Method)
	}
	if req.URL == nil || req.URL.Path != path {
		t.Errorf("path = %v, want %s", req.URL, path)
	}
	if got := req.Header.Get("Authorization"); got != "Bearer test-key" {
		t.Errorf("Authorization = %q, want Bearer test-key", got)
	}
}
