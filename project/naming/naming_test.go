package naming

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/ryotaro612/petshop/db"
	"github.com/ryotaro612/petshop/project"
)

// serve sends one request through a mux with step 1's routes, as the app
// registers them.
func serve(t *testing.T, db *sqlx.DB, method, target, form string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(form)).WithContext(t.Context())
	if form != "" {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	rec := httptest.NewRecorder()
	store := project.NewStore(db, slog.New(slog.DiscardHandler))
	sut := http.NewServeMux()
	sut.Handle("GET /projects/new", NewStartPageHandler())
	sut.Handle("POST /projects", NewCreateHandler(store))
	sut.Handle("GET /projects/{id}", NewPageHandler(store))
	sut.Handle("POST /projects/{id}/name", NewRenameHandler(store))
	sut.ServeHTTP(rec, req)
	return rec
}

// create makes a project named name and returns its id.
func create(t *testing.T, db *sqlx.DB, name string) string {
	t.Helper()
	p, err := project.NewStore(db, slog.New(slog.DiscardHandler)).Create(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}
	return p.ProjectID
}

func TestCreate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		form        string
		wantProblem string
	}{
		{name: "creates a project with a trimmed name", form: "name=" + url.QueryEscape("  Alice idle  ")},
		{name: "rejects an empty name", form: "name=" + url.QueryEscape("   "), wantProblem: "Enter a name."},
		{name: "rejects a name over 100 characters", form: "name=" + strings.Repeat("あ", 101), wantProblem: "Use at most 100 characters."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			body := serve(t, testDB(t), http.MethodPost, "/projects", tt.form).Body.String()
			if tt.wantProblem != "" {
				if !strings.Contains(body, tt.wantProblem) || strings.Contains(body, `id="main"`) {
					t.Errorf("POST /projects with %s: body = %s, want the form with %q", tt.form, body, tt.wantProblem)
				}
				return
			}
			for _, want := range []string{`<title id="title">Alice idle | Petshop</title>`, `id="main"`, "history.pushState"} {
				if !strings.Contains(body, want) {
					t.Errorf("POST /projects with %s: body is missing %q:\n%s", tt.form, want, body)
				}
			}
		})
	}
}

func TestRename(t *testing.T) {
	t.Parallel()

	t.Run("saves a new name", func(t *testing.T) {
		t.Parallel()
		db := testDB(t)
		id := create(t, db, "Alice idle")

		body := serve(t, db, http.MethodPost, "/projects/"+id+"/name", "name=Alice+wave").Body.String()

		if !strings.Contains(body, "Alice wave | Petshop") || !strings.Contains(body, "Saved.") {
			t.Errorf("POST /projects/%s/name with name=Alice wave: body = %s, want the new title and \"Saved.\"", id, body)
		}
		if page := serve(t, db, http.MethodGet, "/projects/"+id, "").Body.String(); !strings.Contains(page, "Alice wave") {
			t.Errorf("GET /projects/%s after the rename: page = %s, want it to show \"Alice wave\"", id, page)
		}
	})

	t.Run("rejects an empty name", func(t *testing.T) {
		t.Parallel()
		db := testDB(t)
		id := create(t, db, "Alice idle")

		body := serve(t, db, http.MethodPost, "/projects/"+id+"/name", "name=").Body.String()

		if !strings.Contains(body, "Enter a name.") {
			t.Errorf("POST /projects/%s/name with an empty name: body = %s, want \"Enter a name.\"", id, body)
		}
	})
}

func TestPageNotFound(t *testing.T) {
	t.Parallel()
	db := testDB(t)
	for _, path := range []string{"/projects/not-a-uuid", "/projects/0193a7c0-0000-7000-8000-000000000000"} {
		if rec := serve(t, db, http.MethodGet, path, ""); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, rec.Code)
		}
	}
}

func TestPageStoreFailure(t *testing.T) {
	t.Parallel()
	db := testDB(t)
	id := create(t, db, "Alice idle")
	// A closed database makes the store fail with an error other than ErrNotFound.
	db.Close()

	rec := serve(t, db, http.MethodGet, "/projects/"+id, "")

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("GET /projects/%s with the database closed = %d, want 500", id, rec.Code)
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
