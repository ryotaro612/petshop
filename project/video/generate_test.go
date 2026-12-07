package video

import (
	"bytes"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/ryotaro612/petshop/project/video/videotest"
)

func TestGenerate(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.selectImage(t, videotest.PNG)

	body := a.generate(t, form())

	sent := a.runpod.Sent()
	if len(sent) != 1 {
		t.Fatalf("POST %s sent %d Runpod jobs, want 1", Path(a.projectID), len(sent))
	}
	got := sent[0]
	if got.Prompt != "She waves" || got.NegativePrompt != "blur" || got.Resolution != "720p" || got.Duration != 3 || got.EnableSafetyChecker {
		t.Errorf("POST %s sent %+v, want the prompts at 720p for 3 s with the safety checker off", Path(a.projectID), got)
	}
	id := videoID(t, body)
	key := "videos/" + id + "/source"
	if uploaded, ok := a.uploader.Uploaded(key); !ok || !bytes.Equal(uploaded, videotest.PNG) || got.Image != "https://r2.example/"+key {
		t.Errorf("POST %s sent image %q; want the selected image uploaded at %s", Path(a.projectID), got.Image, key)
	}
	for _, want := range []string{"She waves", "Waiting in Runpod", `>Seed</dt>`} {
		if !strings.Contains(body, want) {
			t.Errorf("POST %s: body is missing %q", Path(a.projectID), want)
		}
	}
}

func TestGenerateKeepsSeed(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.selectImage(t, videotest.PNG)
	fields := form()
	fields.Set("seed", "42")

	body := a.generate(t, fields)

	if sent := a.runpod.Sent(); len(sent) != 1 || sent[0].Seed != 42 || !strings.Contains(body, `<dd class="cds--type-body-compact-01">42</dd>`) {
		t.Errorf("POST %s with seed 42 sent %+v, want seed 42 sent and shown", Path(a.projectID), sent)
	}
}

func TestGenerateRejects(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		field string
		value string
		want  string
	}{
		{name: "empty prompt", field: "prompt", value: "  ", want: "Enter a prompt."},
		{name: "unknown resolution", field: "resolution", value: "4k", want: "Choose 480p, 720p or 1080p."},
		{name: "seed that is not a number", field: "seed", value: "abc", want: "Enter a seed from 0"},
		{name: "negative seed", field: "seed", value: "-1", want: "Enter a seed from 0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			a := newApp(t)
			a.selectImage(t, videotest.PNG)
			fields := form()
			fields.Set(tt.field, tt.value)

			body := a.generate(t, fields)

			if !strings.Contains(body, tt.want) {
				t.Errorf("POST %s with %s %q: body = %s, want %q", Path(a.projectID), tt.field, tt.value, body, tt.want)
			}
			if n := len(a.runpod.Sent()); n != 0 {
				t.Errorf("POST %s with %s %q sent %d paid requests, want 0", Path(a.projectID), tt.field, tt.value, n)
			}
		})
	}
}

func TestGenerateWithoutImage(t *testing.T) {
	t.Parallel()
	a := newApp(t)

	body := a.generate(t, form())

	if want := "Select an image for the video in step 2 first."; !strings.Contains(body, want) {
		t.Errorf("POST %s without a selected image: body = %s, want %q", Path(a.projectID), body, want)
	}
	if n := len(a.runpod.Sent()); n != 0 {
		t.Errorf("POST %s without a selected image sent %d paid requests, want 0", Path(a.projectID), n)
	}
}

func TestGenerateRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.selectImage(t, videotest.PNG)
	a.runpod.Refuse()

	body := a.generate(t, form())

	if want := "Runpod did not accept the request."; !strings.Contains(body, want) {
		t.Errorf("POST %s refused by Runpod: body = %s, want %q", Path(a.projectID), body, want)
	}
	if regexp.MustCompile(`id="video-[0-9a-f-]{36}"`).MatchString(a.page(t)) {
		t.Errorf("POST %s refused by Runpod still lists a video", Path(a.projectID))
	}
}

func TestGenerateEndsBusyState(t *testing.T) {
	t.Parallel()
	a := newApp(t)

	body := a.generate(t, url.Values{})

	if !strings.Contains(body, `"videoStatus":""`) {
		t.Errorf("POST %s does not reset $videoStatus:\n%s", Path(a.projectID), body)
	}
}
