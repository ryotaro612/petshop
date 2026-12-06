package runpod

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
	client := New("test-key", server.Client())
	client.BaseURL = server.URL
	client.PublicURL = server.URL
	return client, got
}

func TestClientGet(t *testing.T) {
	t.Parallel()

	t.Run("sends the key and decodes the answer", func(t *testing.T) {
		t.Parallel()
		sut, req := newFake(t, http.StatusOK, `{"value": "ok"}`)
		var got struct {
			Value string `json:"value"`
		}

		err := sut.Get(t.Context(), "/v2/thing", &got)

		if err != nil || got.Value != "ok" {
			t.Errorf("Get(/v2/thing) = %q, %v; want \"ok\", nil", got.Value, err)
		}
		if req.Method != http.MethodGet || req.URL == nil || req.URL.Path != "/v2/thing" || req.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("Get(/v2/thing) sent %s %v with Authorization %q, want GET /v2/thing with Bearer test-key", req.Method, req.URL, req.Header.Get("Authorization"))
		}
	})

	t.Run("returns a refusal as a StatusError with its code", func(t *testing.T) {
		t.Parallel()
		sut, _ := newFake(t, http.StatusForbidden, `{"title": "Forbidden"}`)
		var v struct{}

		err := sut.Get(t.Context(), "/v2/thing", &v)

		status, ok := errors.AsType[StatusError](err)
		if !ok || status.Code != http.StatusForbidden || !strings.Contains(err.Error(), "403 Forbidden") {
			t.Errorf("Get(/v2/thing) error = %v, want a StatusError with 403", err)
		}
	})

	t.Run("reports a body that is not JSON without a status", func(t *testing.T) {
		t.Parallel()
		sut, _ := newFake(t, http.StatusOK, `not json`)
		var v struct{}

		err := sut.Get(t.Context(), "/v2/thing", &v)

		if _, isStatus := errors.AsType[StatusError](err); err == nil || isStatus || !strings.Contains(err.Error(), "/v2/thing") {
			t.Errorf("Get(/v2/thing) error = %v, want a decoding error naming the path", err)
		}
	})
}

func TestClientUnreachable(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.NotFoundHandler())
	sut := New("test-key", server.Client())
	sut.BaseURL = server.URL
	server.Close() // nothing listens at BaseURL anymore
	var v struct{}
	err := sut.Get(t.Context(), "/v2/thing", &v)
	if _, isStatus := errors.AsType[StatusError](err); err == nil || isStatus {
		t.Errorf("Get(/v2/thing) error = %v, want a connection error without a status", err)
	}
}
