package videotest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/ryotaro612/petshop/runpod"
)

// MP4 starts like an MP4 file, so it is served as video/mp4; it is every
// finished job's video.
var MP4 = []byte("\x00\x00\x00\x18ftypmp42\x00\x00\x00\x00mp42isom")

// PNG is a 1x1 PNG, for the image a video is generated from.
var PNG = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89\x00\x00\x00\rIDATx\x9cc\xf8\xff\xff?\x00\x05\xfe\x02\xfe\xa7\x35\x81\x84\x00\x00\x00\x00IEND\xaeB`\x82")

// Runpod is a fake WAN 2.5 Public Endpoint. It accepts every job unless
// Refuse was called, answers /status with what Answer set, and serves MP4 at
// /result.mp4.
type Runpod struct {
	// URL is where it listens.
	URL string
	mu  sync.Mutex
	// inputs are the accepted jobs' inputs; the nth has the id job-n.
	inputs []runpod.VideoInput
	refuse bool
	// status is the /status answer; empty answers 404, as for a job Runpod
	// no longer keeps.
	status string
	// onRun runs while a job is being accepted, before the answer.
	onRun  func()
	client *http.Client
}

// NewRunpod starts a fake that lives until the test ends.
func NewRunpod(t *testing.T) *Runpod {
	t.Helper()
	f := &Runpod{}
	server := httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(server.Close)
	f.URL, f.client = server.URL, server.Client()
	return f
}

// Client returns a runpod.Client that calls the fake.
func (f *Runpod) Client() runpod.Client {
	client := runpod.New("test-key", f.client)
	client.BaseURL, client.PublicURL = f.URL, f.URL
	return client
}

func (f *Runpod) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/wan-2-5/run":
		if f.refuse {
			http.Error(w, `{"error": "Invalid image URL"}`, http.StatusBadRequest)
			return
		}
		var body struct{ Input runpod.VideoInput }
		json.NewDecoder(r.Body).Decode(&body)
		f.inputs = append(f.inputs, body.Input)
		if f.onRun != nil {
			f.onRun()
		}
		fmt.Fprintf(w, `{"id": "job-%d", "status": "IN_QUEUE"}`, len(f.inputs))
	case strings.HasPrefix(r.URL.Path, "/wan-2-5/status/"):
		if f.status == "" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(f.status))
	case r.URL.Path == "/result.mp4":
		w.Write(MP4)
	default:
		http.NotFound(w, r)
	}
}

// Sent returns the inputs of the jobs the fake accepted.
func (f *Runpod) Sent() []runpod.VideoInput {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]runpod.VideoInput(nil), f.inputs...)
}

// Answer sets the /status answer; empty makes it answer 404.
func (f *Runpod) Answer(status string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status = status
}

// Complete makes /status answer that the job completed, with MP4 as its
// video and cost in USD.
func (f *Runpod) Complete(cost float64) string {
	answer := fmt.Sprintf(`{"status": "COMPLETED", "output": {"result": "%s/result.mp4", "cost": %g}}`, f.URL, cost)
	f.Answer(answer)
	return answer
}

// OnRun makes the fake call do while it accepts a job, before it answers,
// so a test can act at the moment a request becomes billed.
func (f *Runpod) OnRun(do func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.onRun = do
}

// Refuse makes the fake refuse every new job.
func (f *Runpod) Refuse() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refuse = true
}
