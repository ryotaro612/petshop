package app

import (
	"log/slog"
	"net/http"

	"github.com/starfederation/datastar-go/datastar"
)

// NewHealthHandler answers Datastar's request by patching the #health element.
func NewHealthHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sse := datastar.NewSSE(w, r)
		if err := sse.PatchElementTempl(health("ok")); err != nil {
			slog.Error("patch health", "err", err)
		}
	})
}
