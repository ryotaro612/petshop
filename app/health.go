package app

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

// Health is the body of GET /v1/health.
type Health struct {
	Status string `json:"status"`
}

// NewHealthHandler reports that the server is up as a JSON object. Datastar
// merges a JSON response into its signals, so the page can show $status.
func NewHealthHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(Health{Status: "ok"}); err != nil {
			slog.Error("write health", "err", err)
		}
	})
}
