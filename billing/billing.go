// Package billing shows the Runpod account's balance on the Balance page,
// explaining why it is unavailable when Runpod does not return it.
package billing

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"

	"github.com/ryotaro612/petshop/runpod"
	"github.com/starfederation/datastar-go/datastar"
)

// Balance is the account's credit, from GET /v2/billing/balance, which needs
// an API key with the billing:read scope.
type Balance struct {
	Amount float64 `json:"balanceAmount"` // USD
	Mode   string  `json:"billingMode"`   // PREPAID or POSTPAID
}

// getBalance asks Runpod for the account balance.
func getBalance(ctx context.Context, client runpod.Client) (Balance, error) {
	var b Balance
	err := client.Get(ctx, "/v2/billing/balance", &b)
	return b, err
}

// NewBalanceHandler answers the balance page's Datastar request for the
// #balance fragment: the current balance, or why it is unavailable.
func NewBalanceHandler(client runpod.Client) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sse := datastar.NewSSE(w, r)
		balance, err := getBalance(r.Context(), client)
		if err != nil {
			slog.Error("billing balance", "err", err)
			sse.PatchElementTempl(unavailable(unavailableReason(err)))
			return
		}
		sse.PatchElementTempl(balanceFragment(balance))
	})
}

// unavailableReason explains why the balance could not be loaded and what the
// user can do about it, which Carbon requires in an error notification.
func unavailableReason(err error) string {
	if status, ok := errors.AsType[runpod.StatusError](err); ok {
		switch {
		case status.Code == http.StatusUnauthorized:
			return "Runpod did not accept the API key. Check the RunPod item in 1Password, then restart the app."
		case status.Code == http.StatusForbidden:
			return "The API key is not allowed to read billing. Give it the billing:read permission on Runpod, then reload the page."
		case status.Code == http.StatusTooManyRequests:
			return "Runpod is limiting requests. Wait a minute, then reload the page."
		case status.Code >= 500:
			return "Runpod is having trouble. Reload the page in a few minutes."
		}
	}
	// The HTTP client reports a failed connection or a timeout as *url.Error.
	if _, ok := errors.AsType[*url.Error](err); ok {
		return "Could not reach Runpod. Check the internet connection, then reload the page."
	}
	return "Runpod gave an unexpected answer. Reload the page; if it keeps failing, check the app's log."
}
