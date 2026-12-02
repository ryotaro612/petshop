package app

import (
	"log/slog"
	"net/http"

	"github.com/ryotaro612/petshop/runpod"
)

// NewBalanceHandler answers the billing page's Datastar request for the
// #billing-balance fragment: the current balance and billing mode.
func NewBalanceHandler(client runpod.Client) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if !client.Configured() {
			billingMessage(billingBalanceID, "Set RUNPOD_API_KEY (an API key with billing:read) to see the balance.").Render(r.Context(), w)
			return
		}
		balance, err := client.Balance(r.Context())
		if err != nil {
			slog.Error("billing balance", "err", err)
			billingMessage(billingBalanceID, "Could not load the balance from Runpod.").Render(r.Context(), w)
			return
		}
		billingBalance(balance).Render(r.Context(), w)
	})
}

// NewUsageHandler answers the billing page's Datastar request for the
// #billing-usage fragment: the daily Public Endpoint spending.
func NewUsageHandler(client runpod.Client) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if !client.Configured() {
			billingMessage(billingUsageID, "Set RUNPOD_API_KEY (an API key with billing:read) to see the spending.").Render(r.Context(), w)
			return
		}
		spending, err := client.EndpointSpending(r.Context())
		if err != nil {
			slog.Error("billing usage", "err", err)
			billingMessage(billingUsageID, "Could not load the spending from Runpod.").Render(r.Context(), w)
			return
		}
		billingUsage(spending).Render(r.Context(), w)
	})
}
