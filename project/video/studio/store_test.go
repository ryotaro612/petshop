package studio

import (
	"log/slog"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/ryotaro612/petshop/db/dbtest"
	"github.com/ryotaro612/petshop/project"
	"github.com/ryotaro612/petshop/project/video/videotest"
)

// fixture is step 3's logic on a new database: a project with a selected
// image, a fake Runpod and a fake R2.
type fixture struct {
	store     Store
	generator Generator
	worker    Worker
	runpod    *videotest.Runpod
	uploader  videotest.Uploader
	db        *sqlx.DB
	projectID string
	imageID   string
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	db := dbtest.Open(t)
	logger := slog.New(slog.DiscardHandler)
	p, err := project.NewStore(db, logger).Create(t.Context(), "Alice idle")
	if err != nil {
		t.Fatal(err)
	}
	const imageID = "0193a7c0-0000-7000-8000-0000000000a1"
	if _, err := db.Exec("INSERT INTO images (image_id, project_id, name, data) VALUES (?, ?, 'alice.png', ?)", imageID, p.ProjectID, videotest.PNG); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO selected_images (project_id, image_id) VALUES (?, ?)", p.ProjectID, imageID); err != nil {
		t.Fatal(err)
	}
	fake := videotest.NewRunpod(t)
	uploader := videotest.NewUploader("https://r2.example")
	store := NewStore(db, logger)
	return fixture{
		store: store, generator: NewGenerator(store, fake.Client(), uploader), worker: NewWorker(db, logger, fake.Client(), uploader, videotest.FFmpeg(t, silentMP4)),
		runpod: fake, uploader: uploader, db: db, projectID: p.ProjectID, imageID: imageID,
	}
}

// silentMP4 is what the fixture's ffmpeg writes for every video.
var silentMP4 = append(append([]byte{}, videotest.MP4...), "silent"...)

// request is a valid request: a prompt at 720p with seed 42.
var request = Request{Prompt: "She waves", NegativePrompt: "blur", Resolution: "720p", Duration: Duration, Seed: 42}

// generated sends request and returns the new video's id.
func (f fixture) generated(t *testing.T) string {
	t.Helper()
	if err := f.generator.Generate(t.Context(), f.projectID, request); err != nil {
		t.Fatal(err)
	}
	list, err := f.store.List(t.Context(), f.projectID)
	if err != nil || len(list.Videos) == 0 {
		t.Fatalf("List after Generate = %+v, %v; want a video", list, err)
	}
	return list.Videos[0].VideoID
}

func TestStoreSchemaRefuses(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// change breaks a rule on a project whose video v1 is selected,
		// whose v2 came back too, whose v3 failed, and whose v4 asked
		// another model.
		change string
	}{
		{name: "a second selected video", change: "INSERT INTO selected_videos (project_id, video_id) VALUES ($1, 'v2')"},
		{name: "a video for a failed request", change: "INSERT INTO videos (video_id, data) VALUES ('v3', x'00')"},
		{name: "a failure for a request with a video", change: "INSERT INTO finished_video_jobs (video_job_id, succeeded) VALUES ('v1', 0)"},
		{name: "a WAN 2.5 row for another model's request", change: `INSERT INTO wan25_jobs (video_job_id, prompt, negative_prompt, resolution, duration, seed, runpod_job_id, response)
			VALUES ('v4', 'p', '', '720p', 3, 1, 'job', '{}')`},
		{name: "a change of a WAN 2.5 request's model", change: "UPDATE video_jobs SET model = 'other' WHERE video_job_id = 'v1'"},
		{name: "an empty prompt", change: "UPDATE wan25_jobs SET prompt = '' WHERE video_job_id = 'v1'"},
		{name: "a duration WAN 2.5 does not take", change: "UPDATE wan25_jobs SET duration = 2 WHERE video_job_id = 'v1'"},
		{name: "a negative seed", change: "UPDATE wan25_jobs SET seed = -1 WHERE video_job_id = 'v1'"},
		{name: "a seed over 32 bits", change: "UPDATE wan25_jobs SET seed = 2147483648 WHERE video_job_id = 'v1'"},
		{name: "a Runpod job recorded twice", change: `INSERT INTO wan25_jobs (video_job_id, prompt, negative_prompt, resolution, duration, seed, runpod_job_id, response)
			VALUES ('v2', 'p', '', '720p', 3, 1, 'job', '{}')`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			imageID := f.imageID
			setup := []struct {
				query string
				args  []any
			}{
				{query: "INSERT INTO video_models (model) VALUES ('other')"},
				{query: `INSERT INTO video_jobs (video_job_id, project_id, image_id, model)
					VALUES ('v1', $1, $2, 'wan-2-5'), ('v2', $1, $2, 'wan-2-5'), ('v3', $1, $2, 'wan-2-5'), ('v4', $1, $2, 'other')`,
					args: []any{f.projectID, imageID}},
				{query: `INSERT INTO wan25_jobs (video_job_id, prompt, negative_prompt, resolution, duration, seed, runpod_job_id, response)
					VALUES ('v1', 'p', '', '720p', 3, 1, 'job', '{}')`},
				{query: "INSERT INTO finished_video_jobs (video_job_id, succeeded) VALUES ('v1', 1), ('v2', 1), ('v3', 0)"},
				{query: "INSERT INTO videos (video_id, data) VALUES ('v1', x'00'), ('v2', x'00')"},
				{query: "INSERT INTO selected_videos (project_id, video_id) VALUES ($1, 'v1')", args: []any{f.projectID}},
			}
			for _, q := range setup {
				if _, err := f.db.Exec(q.query, q.args...); err != nil {
					t.Fatalf("%s: %v", q.query, err)
				}
			}
			var args []any
			if strings.Contains(tt.change, "$1") {
				args = []any{f.projectID}
			}

			_, err := f.db.Exec(tt.change, args...)

			if err == nil {
				t.Errorf("%s succeeded, want the keys to refuse %s", tt.change, tt.name)
			}
		})
	}
}
