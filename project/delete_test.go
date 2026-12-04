package project

import (
	"net/http"
	"strings"
	"testing"

	"github.com/ryotaro612/petshop/db/dbtest"
)

func TestProjectDelete(t *testing.T) {
	t.Parallel()
	db := dbtest.Open(t)
	id := create(t, db, "Alice idle")

	body := serve(t, db, http.MethodDelete, "/projects/"+id, "").Body.String()
	for _, want := range []string{"data: selector #project-" + id, "data: mode remove"} {
		if !strings.Contains(body, want) {
			t.Errorf("DELETE /projects/%s: body is missing %q, want Datastar to remove the tile:\n%s", id, want, body)
		}
	}
	if tiles := search(t, db, ""); strings.Contains(tiles, id) {
		t.Errorf("GET /projects after the delete: body = %s, want no tile for %s", tiles, id)
	}
}

func TestProjectDeleteNotFound(t *testing.T) {
	t.Parallel()
	db := dbtest.Open(t)
	path := "/projects/0193a7c0-0000-7000-8000-000000000000"

	rec := serve(t, db, http.MethodDelete, path, "")

	if rec.Code != http.StatusNotFound {
		t.Errorf("DELETE %s = %d, want 404", path, rec.Code)
	}
}

func TestProjectDeleteStoreFailure(t *testing.T) {
	t.Parallel()
	db := dbtest.Open(t)
	id := create(t, db, "Alice idle")
	// A closed database makes the store fail with an error other than ErrNotFound.
	db.Close()

	rec := serve(t, db, http.MethodDelete, "/projects/"+id, "")

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("DELETE /projects/%s with the database closed = %d, want 500", id, rec.Code)
	}
}
