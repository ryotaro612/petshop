package project

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/ryotaro612/petshop/db"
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

// list returns the #projects fragment for the search q.
func list(t *testing.T, db *sqlx.DB, q string) string {
	t.Helper()
	signals, err := json.Marshal(map[string]string{"q": q})
	if err != nil {
		t.Fatal(err)
	}
	return serve(t, db, http.MethodGet, "/projects?datastar="+url.QueryEscape(string(signals)), "").Body.String()
}

func TestProjectList(t *testing.T) {
	t.Parallel()
	db := testDB(t)
	older := create(t, db, "Alice idle")
	newer := create(t, db, "Bob 100%_wave")
	// Make the order depend on updated_at, not on creation order.
	if _, err := db.Exec("UPDATE projects SET updated_at = '2000-01-01 00:00:00' WHERE project_id = ?", newer); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name   string
		q      string
		want   []string
		absent []string
	}{
		{name: "lists the most recently updated first", q: "", want: []string{older, newer}},
		{name: "filters by a part of the name", q: "lic", want: []string{older}, absent: []string{newer}},
		{name: "matches % and _ literally", q: "100%_", want: []string{newer}, absent: []string{older}},
		{name: "says when nothing matches", q: "zzz", want: []string{"No project name contains"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			body := list(t, db, tt.q)
			last := -1
			for _, want := range tt.want {
				i := strings.Index(body, want)
				if i < 0 {
					t.Errorf("GET /projects with q=%q: body is missing %q:\n%s", tt.q, want, body)
					continue
				}
				if i < last {
					t.Errorf("GET /projects with q=%q: %q appears out of order:\n%s", tt.q, want, body)
				}
				last = i
			}
			for _, absent := range tt.absent {
				if strings.Contains(body, absent) {
					t.Errorf("GET /projects with q=%q: body has %q, want it filtered out:\n%s", tt.q, absent, body)
				}
			}
		})
	}
}

func TestProjectListPage(t *testing.T) {
	t.Parallel()
	db := testDB(t)
	id := create(t, db, "On the first load")

	body := serve(t, db, http.MethodGet, "/", "").Body.String()

	if want := `id="` + projectTileID(id) + `"`; !strings.Contains(body, want) {
		t.Errorf("GET / is missing the tile %s, want it in the page without a second request:\n%s", want, body)
	}
	if strings.Contains(body, "Loading") {
		t.Errorf("GET / shows a loading state, want the tiles at once:\n%s", body)
	}
}

func TestProjectDelete(t *testing.T) {
	t.Parallel()
	db := testDB(t)
	id := create(t, db, "Alice idle")

	body := serve(t, db, http.MethodDelete, "/projects/"+id, "").Body.String()
	for _, want := range []string{"data: selector #project-" + id, "data: mode remove"} {
		if !strings.Contains(body, want) {
			t.Errorf("DELETE /projects/%s: body is missing %q, want Datastar to remove the tile:\n%s", id, want, body)
		}
	}
	if tiles := list(t, db, ""); strings.Contains(tiles, id) {
		t.Errorf("GET /projects after the delete: body = %s, want no tile for %s", tiles, id)
	}
}

func TestProjectDeleteNotFound(t *testing.T) {
	t.Parallel()
	db := testDB(t)
	path := "/projects/0193a7c0-0000-7000-8000-000000000000"

	rec := serve(t, db, http.MethodDelete, path, "")

	if rec.Code != http.StatusNotFound {
		t.Errorf("DELETE %s = %d, want 404", path, rec.Code)
	}
}

func TestProjectDeleteStoreFailure(t *testing.T) {
	t.Parallel()
	db := testDB(t)
	id := create(t, db, "Alice idle")
	// A closed database makes the store fail with an error other than ErrNotFound.
	db.Close()

	rec := serve(t, db, http.MethodDelete, "/projects/"+id, "")

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("DELETE /projects/%s with the database closed = %d, want 500", id, rec.Code)
	}
}

// testDB opens a database in a temporary file that is closed after the test.
func testDB(t *testing.T) *sqlx.DB {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}
