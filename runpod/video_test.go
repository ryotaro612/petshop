package runpod

import (
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// request is what a fake Public Endpoint received.
type request struct {
	method, path, auth string
	body               []byte
}

// newPublicFake starts a fake Public Endpoint that answers every request with
// status and body, and returns a client pointed at it and the last request.
func newPublicFake(t *testing.T, status int, body string) (Client, *request) {
	t.Helper()
	got := new(request)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		*got = request{method: r.Method, path: r.URL.Path, auth: r.Header.Get("Authorization"), body: b}
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	client := New("test-key", server.Client())
	client.BaseURL = server.URL
	client.PublicURL = server.URL
	return client, got
}

func TestStartVideo(t *testing.T) {
	t.Parallel()
	sut, req := newPublicFake(t, http.StatusOK, `{"id": "job-1", "status": "IN_QUEUE"}`)
	in := VideoInput{Prompt: "she waves", NegativePrompt: "blur", Image: "https://r2.example/a.png", Duration: 3, Resolution: "720p", Seed: 42}

	got, err := sut.StartVideo(t.Context(), "wan-2-5", in)

	if err != nil || got.ID != "job-1" || string(got.Raw) != `{"id": "job-1", "status": "IN_QUEUE"}` {
		t.Fatalf("StartVideo = %+v, %v; want job-1 with Runpod's raw answer", got, err)
	}
	if req.method != http.MethodPost || req.path != "/wan-2-5/run" || req.auth != "Bearer test-key" {
		t.Errorf("StartVideo sent %s %s with %q, want POST /wan-2-5/run with Bearer test-key", req.method, req.path, req.auth)
	}
	var sent struct {
		Input map[string]any `json:"input"`
	}
	if err := json.Unmarshal(req.body, &sent); err != nil {
		t.Fatalf("StartVideo body %s: %v", req.body, err)
	}
	// The seed is always sent, since the answer does not report it, and the
	// safety checker is always off.
	if sent.Input["seed"] != float64(42) || sent.Input["enable_safety_checker"] != false || sent.Input["image"] != in.Image {
		t.Errorf("StartVideo input = %v, want seed 42, enable_safety_checker false and the image URL", sent.Input)
	}
}

func TestStartVideoRefused(t *testing.T) {
	t.Parallel()
	sut, _ := newPublicFake(t, http.StatusBadRequest, `{"error": "Invalid image URL"}`)

	_, err := sut.StartVideo(t.Context(), "wan-2-5", VideoInput{})

	if status, ok := errors.AsType[StatusError](err); !ok || status.Code != http.StatusBadRequest {
		t.Errorf("StartVideo error = %v, want a StatusError with 400", err)
	}
}

func TestStartVideoWithoutJobID(t *testing.T) {
	t.Parallel()
	sut, _ := newPublicFake(t, http.StatusOK, `{}`)

	_, err := sut.StartVideo(t.Context(), "wan-2-5", VideoInput{})

	if err == nil {
		t.Error("StartVideo with an answer without an id = nil error, want one")
	}
}

func TestStatus(t *testing.T) {
	t.Parallel()
	sut, req := newPublicFake(t, http.StatusOK,
		`{"id": "job-1", "status": "COMPLETED", "output": {"result": "https://cdn.example/v.mp4", "cost": 0.3}}`)

	got, err := sut.Status(t.Context(), "wan-2-5", "job-1")

	if err != nil || got.Status != "COMPLETED" || got.Output.Result != "https://cdn.example/v.mp4" || got.Output.Cost != 0.3 || len(got.Raw) == 0 {
		t.Errorf("Status = %+v, %v; want COMPLETED with the result URL, cost 0.3 and the raw answer", got, err)
	}
	if req.method != http.MethodGet || req.path != "/wan-2-5/status/job-1" {
		t.Errorf("Status sent %s %s, want GET /wan-2-5/status/job-1", req.method, req.path)
	}
}

func TestDownload(t *testing.T) {
	t.Parallel()
	sut, req := newPublicFake(t, http.StatusOK, "video bytes")

	got, err := sut.Download(t.Context(), sut.PublicURL+"/v.mp4")

	if err != nil || string(got) != "video bytes" {
		t.Errorf("Download = %q, %v; want the file", got, err)
	}
	// The result URL is public; the API key is not sent to another host.
	if req.auth != "" {
		t.Errorf("Download sent Authorization %q, want none", req.auth)
	}
}

func TestVideoPrice(t *testing.T) {
	t.Parallel()
	wan, _ := ModelBySlug("wan-2-5")
	tests := []struct {
		name       string
		resolution string
		seconds    int
		want       float64
		wantOK     bool
	}{
		{name: "480p", resolution: "480p", seconds: 3, want: 0.15, wantOK: true},
		{name: "720p", resolution: "720p", seconds: 3, want: 0.30, wantOK: true},
		{name: "1080p, 10 s", resolution: "1080p", seconds: 10, want: 1.50, wantOK: true},
		{name: "resolution not offered", resolution: "4k", seconds: 3, wantOK: false},
		{name: "length not offered", resolution: "720p", seconds: 2, wantOK: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, ok := wan.VideoPrice(tt.resolution, tt.seconds)

			if ok != tt.wantOK || math.Abs(got-tt.want) > 1e-9 {
				t.Errorf("VideoPrice(%s, %d) = %v, %v; want %v, %v", tt.resolution, tt.seconds, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func TestDownloadOutlastsTheClientTimeout(t *testing.T) {
	t.Parallel()
	// The file takes longer to arrive than the client allows an API call.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
		w.Write([]byte("video bytes"))
	}))
	t.Cleanup(server.Close)
	httpClient := server.Client()
	httpClient.Timeout = 50 * time.Millisecond
	sut := New("test-key", httpClient)

	got, err := sut.Download(t.Context(), server.URL+"/v.mp4")

	if err != nil || string(got) != "video bytes" {
		t.Errorf("Download of a file slower than the client's timeout = %q, %v; want the file", got, err)
	}
}
