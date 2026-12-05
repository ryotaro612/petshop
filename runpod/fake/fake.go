// Package fake stands in for Runpod's video Public Endpoints and the R2
// bucket, so step 3 can be tried without paid requests (petshop -fake-runpod,
// which make dev passes). It answers /run and /status like Runpod and serves
// one MP4 as every job's result.
//
// It follows these specifications, and the real run recorded in
// outputs/wan25-*.jsonl:
//   - /run and /status: https://docs.runpod.io/serverless/endpoints/operation-reference
//   - WAN 2.5's input and output: https://docs.runpod.io/public-endpoints/models/wan-2-5
package fake

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"net"
	"net/http"
	"os"
	"sync"
	"time"
	"uuid"

	"github.com/ryotaro612/petshop/runpod"
)

// Server is a fake of Runpod's Public Endpoints on 127.0.0.1. Its jobs live
// in memory, so after a restart it no longer knows them and answers 404, as
// Runpod does for a job it has forgotten.
type Server struct {
	// URL is where it listens; point runpod.Client's PublicURL at it.
	URL string
	// queued and running are how long a job stays IN_QUEUE, then IN_PROGRESS.
	queued, running time.Duration
	video           string
	// jobs is shared by pointer with the handler goroutines.
	mu   *sync.Mutex
	jobs map[string]job
}

// job is an accepted job, when it was accepted, and the worker it runs on.
type job struct {
	input  runpod.VideoInput
	model  string
	start  time.Time
	worker string
}

// Start serves the MP4 at video as every job's result, with each job queued
// for queued and then in progress for running, until ctx is canceled.
func Start(ctx context.Context, video string, queued, running time.Duration) (Server, error) {
	if _, err := os.Stat(video); err != nil {
		return Server{}, fmt.Errorf("fake Runpod video: %w", err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return Server{}, err
	}
	s := Server{URL: "http://" + ln.Addr().String(), queued: queued, running: running, video: video, mu: new(sync.Mutex), jobs: map[string]job{}}
	server := &http.Server{Handler: s.handler()}
	go server.Serve(ln)
	go func() {
		<-ctx.Done()
		server.Close()
	}()
	return s, nil
}

func (s Server) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /{model}/run", s.run)
	mux.HandleFunc("GET /{model}/status/{id}", s.status)
	mux.HandleFunc("GET /videos/{id}", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, s.video)
	})
	return mux
}

// run accepts a job, as Runpod's /run does
// (https://docs.runpod.io/serverless/endpoints/operation-reference).
func (s Server) run(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Input runpod.VideoInput `json:"input"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, `{"error": "invalid JSON"}`, http.StatusBadRequest)
		return
	}
	// Runpod's ids are a UUID with a suffix, such as "d5401530-…-e1".
	id := uuid.NewV4().String() + "-e1"
	s.mu.Lock()
	s.jobs[id] = job{input: body.Input, model: r.PathValue("model"), start: time.Now(), worker: workerID()}
	s.mu.Unlock()
	writeJSON(w, map[string]string{"id": id, "status": "IN_QUEUE"})
}

// workerID returns an id like Runpod's workers', 14 lower-case letters and
// digits, such as "4pwhgdy8ualmek".
func workerID() string {
	const chars = "abcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, 14)
	for i := range b {
		b[i] = chars[rand.IntN(len(chars))]
	}
	return string(b)
}

// status answers with the job's state by its age, with the fields Runpod
// sends (outputs/wan25-*.jsonl recorded a real run): once the job runs, the
// time it waited (delayTime) and its worker, and once it is done, the time it
// ran (executionTime), the video's URL and the estimated price as its cost.
func (s Server) status(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.mu.Lock()
	j, ok := s.jobs[id]
	s.mu.Unlock()
	if !ok || j.model != r.PathValue("model") {
		http.Error(w, `{"error": "job not found"}`, http.StatusNotFound)
		return
	}
	age := time.Since(j.start)
	switch {
	case age < s.queued:
		writeJSON(w, map[string]string{"id": id, "status": "IN_QUEUE"})
	case age < s.queued+s.running:
		writeJSON(w, map[string]any{"id": id, "status": "IN_PROGRESS",
			"delayTime": s.queued.Milliseconds(), "workerId": j.worker})
	default:
		cost := 0.0
		if m, ok := runpod.ModelBySlug(j.model); ok {
			cost, _ = m.VideoPrice(j.input.Resolution, j.input.Duration)
		}
		// Runpod reports cents, such as 0.30, not 0.30000000000000004.
		cost = math.Round(cost*100) / 100
		writeJSON(w, map[string]any{"id": id, "status": "COMPLETED",
			"delayTime": s.queued.Milliseconds(), "executionTime": s.running.Milliseconds(), "workerId": j.worker,
			"output": map[string]any{"result": s.URL + "/videos/" + id + ".mp4", "cost": cost}})
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

// Lender stands in for the R2 bucket: the fake Runpod never downloads the
// image, so it keeps nothing and returns a URL that is never fetched.
type Lender struct{}

// Lend returns a placeholder URL for key.
func (Lender) Lend(_ context.Context, key, _ string, _ []byte, _ time.Duration) (string, error) {
	return "https://fake-runpod.invalid/" + key, nil
}

// Remove does nothing, since Lend kept nothing.
func (Lender) Remove(context.Context, string) error { return nil }
