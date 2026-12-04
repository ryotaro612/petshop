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
