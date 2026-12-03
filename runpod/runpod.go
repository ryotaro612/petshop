// Package runpod calls Runpod's REST API (https://docs.runpod.io/api-reference-v2).
package runpod

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// Client calls Runpod's API with one API key. The billing calls need a key
// with the billing:read scope. An empty key means Runpod is not configured.
type Client struct {
	BaseURL    string // https://api.runpod.io; tests point it at a fake server
	apiKey     string
	httpClient http.Client
}

// New returns a client for the real API.
func New(apiKey string) Client {
	return Client{
		BaseURL:    "https://api.runpod.io",
		apiKey:     apiKey,
		httpClient: http.Client{Timeout: 15 * time.Second},
	}
}

// Configured reports whether the client has an API key to call Runpod with.
func (c Client) Configured() bool {
	return c.apiKey != ""
}

// Balance is the account's credit, from GET /v2/billing/balance.
type Balance struct {
	Amount float64 `json:"balanceAmount"` // USD
	Mode   string  `json:"billingMode"`   // PREPAID or POSTPAID
}

// Balance returns the account balance.
func (c Client) Balance(ctx context.Context) (Balance, error) {
	var b Balance
	err := c.get(ctx, "/v2/billing/balance", &b)
	return b, err
}

func (c Client) get(ctx context.Context, path string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("runpod %s: %w", path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("runpod %s: %s", path, resp.Status)
	}
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		return fmt.Errorf("runpod %s: %w", path, err)
	}
	return nil
}
