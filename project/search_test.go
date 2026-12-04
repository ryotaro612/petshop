package project

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/ryotaro612/petshop/db/dbtest"
)

// search returns the #projects fragment for the search q.
func search(t *testing.T, db *sqlx.DB, q string) string {
	t.Helper()
	signals, err := json.Marshal(map[string]string{"q": q})
	if err != nil {
		t.Fatal(err)
	}
	return serve(t, db, http.MethodGet, "/projects?datastar="+url.QueryEscape(string(signals)), "").Body.String()
}

func TestProjectSearch(t *testing.T) {
	t.Parallel()
	db := dbtest.Open(t)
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
		{name: "ignores spaces around the query", q: "  lic  ", want: []string{older}, absent: []string{newer}},
		{name: "matches % and _ literally", q: "100%_", want: []string{newer}, absent: []string{older}},
		{name: "says when nothing matches", q: "zzz", want: []string{"No project name contains"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			body := search(t, db, tt.q)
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

func TestProjectSearchWithoutProjects(t *testing.T) {
	t.Parallel()
	db := dbtest.Open(t)

	body := search(t, db, "")

	if want := "No projects yet."; !strings.Contains(body, want) {
		t.Errorf("GET /projects with no projects: body = %s, want %q", body, want)
	}
}

func TestProjectSearchStoreFailure(t *testing.T) {
	t.Parallel()
	db := dbtest.Open(t)
	// A closed database makes the store fail.
	db.Close()

	body := search(t, db, "")

	if want := "Could not load the projects."; !strings.Contains(body, want) {
		t.Errorf("GET /projects with the database closed: body = %s, want %q", body, want)
	}
}
