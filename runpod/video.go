package runpod

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// VideoInput is the input of an image-to-video job, as WAN 2.5 takes it
// (https://docs.runpod.io/public-endpoints/models/wan-2-5).
type VideoInput struct {
	Prompt         string `json:"prompt"`
	NegativePrompt string `json:"negative_prompt"`
	// Image is a URL Runpod downloads the image from.
	Image string `json:"image"`
	// Duration is in seconds.
	Duration int `json:"duration"`
	// Resolution is 480p, 720p or 1080p.
	Resolution string `json:"resolution"`
	// Seed is sent every time, because the answer does not report it.
	Seed int64 `json:"seed"`
	// EnableSafetyChecker is always false: the app offers only models that
	// let it be turned off.
	EnableSafetyChecker bool `json:"enable_safety_checker"`
}

// Job is a job's state, as /status reports it.
type Job struct {
	ID string `json:"id"`
	// Status is IN_QUEUE, IN_PROGRESS, COMPLETED, FAILED, CANCELLED or
	// TIMED_OUT.
	Status string `json:"status"`
	Output struct {
		// Result is the video's URL; it expires after 7 days.
		Result string `json:"result"`
		// Cost is what the job was billed, in USD.
		Cost float64 `json:"cost"`
	} `json:"output"`
	// Error is why a job failed.
	Error string `json:"error"`
	// Raw is the answer as Runpod sent it, kept so nothing it reported is lost.
	Raw json.RawMessage `json:"-"`
}

// StartVideo sends a paid image-to-video job to the model's Public Endpoint
// and returns the job as Runpod accepted it
// (/run, https://docs.runpod.io/serverless/endpoints/operation-reference).
func (c Client) StartVideo(ctx context.Context, model string, in VideoInput) (Job, error) {
	job, err := c.job(ctx, http.MethodPost, "/"+model+"/run", map[string]VideoInput{"input": in})
	if err == nil && job.ID == "" {
		return Job{}, fmt.Errorf("runpod /%s/run: the answer has no job id", model)
	}
	return job, err
}

// Status returns the state of the model's job with id. Runpod keeps a
// finished job for 30 minutes; after that it answers 404
// (/status, https://docs.runpod.io/serverless/endpoints/operation-reference).
func (c Client) Status(ctx context.Context, model, id string) (Job, error) {
	return c.job(ctx, http.MethodGet, "/"+model+"/status/"+id, nil)
}

// job sends method path to the Public Endpoints and returns the job Runpod
// answers with, keeping its raw JSON.
func (c Client) job(ctx context.Context, method, path string, body any) (Job, error) {
	var raw json.RawMessage
	if err := c.call(ctx, method, c.PublicURL, path, body, &raw); err != nil {
		return Job{}, err
	}
	var job Job
	if err := json.Unmarshal(raw, &job); err != nil {
		return Job{}, fmt.Errorf("runpod %s: %w", path, err)
	}
	job.Raw = raw
	return job, nil
}

// downloadTimeout bounds a download; a video is far larger than an API
// answer, so it gets longer than the client's own timeout.
const downloadTimeout = 5 * time.Minute

// Download returns the file at url, such as a finished job's video, which
// Runpod serves without the API key. It may take up to downloadTimeout.
func (c Client) Download(ctx context.Context, url string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	// The same transport, so the connection pool is shared, without the
	// client's timeout, which would cut a large body off; ctx bounds it.
	client := http.Client{Transport: c.httpClient.Transport}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download: %s", resp.Status)
	}
	return io.ReadAll(resp.Body)
}
