package project

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/ryotaro612/petshop/db/dbtest"
)

// serve sends one request through a mux with the project routes, as the app
// registers them.
func serve(t *testing.T, db *sqlx.DB, method, target, form string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(form)).WithContext(t.Context())
	if form != "" {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	rec := httptest.NewRecorder()
	store := NewStore(db, slog.New(slog.DiscardHandler))
	sut := http.NewServeMux()
	sut.Handle("GET /{$}", NewListPageHandler(store))
	sut.Handle("GET /projects", NewSearchHandler(store))
	sut.Handle("DELETE /projects/{id}", NewDeleteHandler(store))
	sut.ServeHTTP(rec, req)
	return rec
}

// create makes a project named name and returns its id.
func create(t *testing.T, db *sqlx.DB, name string) string {
	t.Helper()
	p, err := NewStore(db, slog.New(slog.DiscardHandler)).Create(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}
	return p.ProjectID
}

func TestProjectListPage(t *testing.T) {
	t.Parallel()
	db := dbtest.Open(t)
	id := create(t, db, "On the first load")

	body := serve(t, db, http.MethodGet, "/", "").Body.String()

	if want := `id="` + projectTileID(id) + `"`; !strings.Contains(body, want) {
		t.Errorf("GET / is missing the tile %s, want it in the page without a second request:\n%s", want, body)
	}
	if strings.Contains(body, "Loading") {
		t.Errorf("GET / shows a loading state, want the tiles at once:\n%s", body)
	}
}

func TestProjectTilePreview(t *testing.T) {
	t.Parallel()
	const (
		imageID = "0193a7c0-0000-7000-8000-0000000000a1"
		videoID = "0193a7c0-0000-7000-8000-0000000000b1"
	)
	// Each case adds to the one before: a saved image, its selection, then a
	// selected video.
	steps := []string{
		"INSERT INTO images (image_id, project_id, name, data) VALUES ('" + imageID + "', $1, 'alice.png', x'00')",
		"INSERT INTO selected_images (project_id, image_id) VALUES ($1, '" + imageID + "')",
		"INSERT INTO video_jobs (video_job_id, project_id, image_id, model) VALUES ('" + videoID + "', $1, '" + imageID + "', 'wan-2-5')",
		"INSERT INTO finished_video_jobs (video_job_id, succeeded) VALUES ('" + videoID + "', 1)",
		"INSERT INTO videos (video_id, data) VALUES ('" + videoID + "', x'00')",
		"INSERT INTO selected_videos (project_id, video_id) VALUES ($1, '" + videoID + "')",
	}
	tests := []struct {
		name  string
		setup []string
		want  string
		// play reports whether the tile's menu offers to play the preview.
		play bool
	}{
		{name: "nothing selected", setup: steps[:1], want: "No image yet"},
		{name: "a selected image", setup: steps[:2], want: `<img src="/images/` + imageID + `"`},
		{name: "a selected video too", setup: steps, want: `<video src="/videos/` + videoID + `#t=0.1"`, play: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			db := dbtest.Open(t)
			id := create(t, db, "Alice idle")
			for _, q := range tt.setup {
				args := []any{}
				if strings.Contains(q, "$1") {
					args = append(args, id)
				}
				if _, err := db.Exec(q, args...); err != nil {
					t.Fatalf("%s: %v", q, err)
				}
			}

			body := serve(t, db, http.MethodGet, "/", "").Body.String()

			if !strings.Contains(body, tt.want) {
				t.Errorf("GET / with %s: the tile's preview is missing %q:\n%s", tt.name, tt.want, body)
			}
			if got := strings.Contains(body, `label="Play video"`); got != tt.play {
				t.Errorf("GET / with %s: the tile's menu offers Play video = %t, want %t", tt.name, got, tt.play)
			}
		})
	}
}
