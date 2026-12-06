// Package runpod calls Runpod's REST API (https://docs.runpod.io/api-reference-v2).
package runpod

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// Client calls Runpod's API with one API key.
type Client struct {
	BaseURL string // https://api.runpod.io; tests point it at a fake server
	// PublicURL is where the Public Endpoints run jobs,
	// https://api.runpod.ai/v2; tests point it at a fake server too.
	PublicURL string
	apiKey    string
	// httpClient is shared by pointer, so the app uses one client and one
	// connection pool for every call.
	httpClient *http.Client
}

// New returns a client for the real API that sends its requests through
// httpClient.
func New(apiKey string, httpClient *http.Client) Client {
	return Client{
		BaseURL:    "https://api.runpod.io",
		PublicURL:  "https://api.runpod.ai/v2",
		apiKey:     apiKey,
		httpClient: httpClient,
	}
}

// StatusError is an answer from Runpod with a status other than 200 OK.
type StatusError struct {
	Path string
	Code int    // for example 401 or 503
	Text string // the status line, for example "401 Unauthorized"
}

func (e StatusError) Error() string {
	return fmt.Sprintf("runpod %s: %s", e.Path, e.Text)
}

// Get sends GET path with the API key and decodes the JSON answer into v. A
// status other than 200 OK is returned as a StatusError.
func (c Client) Get(ctx context.Context, path string, v any) error {
	return c.call(ctx, http.MethodGet, c.BaseURL, path, nil, v)
}

// call sends method base+path with the API key and body, when it is not nil,
// as JSON, and decodes the JSON answer into v. A status other than 200 OK is
// returned as a StatusError.
func (c Client) call(ctx context.Context, method, base, path string, body, v any) error {
	var reqBody io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("runpod %s: %w", path, err)
		}
		reqBody = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, reqBody)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("runpod %s: %w", path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return StatusError{Path: path, Code: resp.StatusCode, Text: resp.Status}
	}
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		return fmt.Errorf("runpod %s: %w", path, err)
	}
	return nil
}
