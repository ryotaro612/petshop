package app

import (
	"log/slog"
	"net/http"

	"github.com/ryotaro612/petshop/runpod"
)

// NewBillingHandler answers the billing page's Datastar request with the
// #billing fragment: the balance and the daily Public Endpoint spending.
// Without an API key, it says so instead of calling Runpod.
func NewBillingHandler(client runpod.Client) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if !client.Configured() {
			billingMessage("Set RUNPOD_API_KEY (an API key with billing:read) to see the balance and spending.").Render(r.Context(), w)
			return
		}
		balance, err := client.Balance(r.Context())
		if err != nil {
			slog.Error("billing balance", "err", err)
			billingMessage("Could not load the balance from Runpod.").Render(r.Context(), w)
			return
		}
		spending, err := client.EndpointSpending(r.Context())
		if err != nil {
			slog.Error("billing spending", "err", err)
			billingMessage("Could not load the spending from Runpod.").Render(r.Context(), w)
			return
		}
		billingSummary(balance, spending).Render(r.Context(), w)
	})
}
