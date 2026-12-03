package billing

import (
	"log/slog"
	"net/http"

	"github.com/ryotaro612/petshop/runpod"
	"github.com/starfederation/datastar-go/datastar"
)

// NewBalanceHandler answers the balance page's Datastar request for the
// #balance fragment: the current balance and billing mode.
func NewBalanceHandler(client runpod.Client) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sse := datastar.NewSSE(w, r)
		if !client.Configured() {
			sse.PatchElementTempl(message("Set RUNPOD_API_KEY (an API key with billing:read) to see the balance."))
			return
		}
		balance, err := client.Balance(r.Context())
		if err != nil {
			slog.Error("billing balance", "err", err)
			sse.PatchElementTempl(message("Could not load the balance from Runpod."))
			return
		}
		sse.PatchElementTempl(balanceFragment(balance))
	})
}
