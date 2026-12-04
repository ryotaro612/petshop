package session

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/ryotaro612/petshop/db"
)

// serve sends one request through a mux with the session routes, as the app
// registers them.
func serve(t *testing.T, db *sqlx.DB, method, target, form string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(form)).WithContext(t.Context())
	if form != "" {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	rec := httptest.NewRecorder()
	sut := http.NewServeMux()
	sut.Handle("GET /sessions", NewTilesHandler(db))
	sut.Handle("POST /sessions", NewCreateHandler(db))
	sut.Handle("GET /sessions/{id}", NewPageHandler(db))
	sut.Handle("POST /sessions/{id}/name", NewRenameHandler(db))
	sut.Handle("DELETE /sessions/{id}", NewDeleteHandler(db))
	sut.ServeHTTP(rec, req)
	return rec
}

var sessionIDPattern = regexp.MustCompile(`/sessions/([0-9a-f-]{36})`)

// create makes a session named name and returns its id.
func create(t *testing.T, db *sqlx.DB, name string) string {
	t.Helper()
	rec := serve(t, db, http.MethodPost, "/sessions", "name="+url.QueryEscape(name))
	m := sessionIDPattern.FindStringSubmatch(rec.Body.String())
	if m == nil {
		t.Fatalf("creating %q did not answer with the session:\n%s", name, rec.Body.String())
	}
	return m[1]
}

// list returns the #sessions fragment for the search q.
func list(t *testing.T, db *sqlx.DB, q string) string {
	t.Helper()
	signals, err := json.Marshal(map[string]string{"q": q})
	if err != nil {
		t.Fatal(err)
	}
	return serve(t, db, http.MethodGet, "/sessions?datastar="+url.QueryEscape(string(signals)), "").Body.String()
}

func TestSessionCreate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		form        string
		wantProblem string
	}{
		{name: "creates a session with a trimmed name", form: "name=" + url.QueryEscape("  Alice idle  ")},
		{name: "rejects an empty name", form: "name=" + url.QueryEscape("   "), wantProblem: "Enter a name."},
		{name: "rejects a name over 100 characters", form: "name=" + strings.Repeat("あ", 101), wantProblem: "Use at most 100 characters."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			db := testDB(t)
			body := serve(t, db, http.MethodPost, "/sessions", tt.form).Body.String()
			if tt.wantProblem != "" {
				if !strings.Contains(body, tt.wantProblem) || strings.Contains(body, `id="main"`) {
					t.Errorf("POST /sessions with %s: body = %s, want the form with %q", tt.form, body, tt.wantProblem)
				}
				return
			}
			for _, want := range []string{`<title id="title">Alice idle | Petshop</title>`, `id="main"`, "history.pushState"} {
				if !strings.Contains(body, want) {
					t.Errorf("POST /sessions with %s: body is missing %q:\n%s", tt.form, want, body)
				}
			}
		})
	}
}

func TestSessionList(t *testing.T) {
	t.Parallel()
	db := testDB(t)
	older := create(t, db, "Alice idle")
	newer := create(t, db, "Bob 100%_wave")
	// Make the order depend on updated_at, not on creation order.
	if _, err := db.Exec("UPDATE sessions SET updated_at = '2000-01-01 00:00:00' WHERE session_id = ?", newer); err != nil {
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
		{name: "says when nothing matches", q: "zzz", want: []string{"No session name contains"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			body := list(t, db, tt.q)
			last := -1
			for _, want := range tt.want {
				i := strings.Index(body, want)
				if i < 0 {
					t.Errorf("GET /sessions with q=%q: body is missing %q:\n%s", tt.q, want, body)
					continue
				}
				if i < last {
					t.Errorf("GET /sessions with q=%q: %q appears out of order:\n%s", tt.q, want, body)
				}
				last = i
			}
			for _, absent := range tt.absent {
				if strings.Contains(body, absent) {
					t.Errorf("GET /sessions with q=%q: body has %q, want it filtered out:\n%s", tt.q, absent, body)
				}
			}
		})
	}
}

func TestSessionRename(t *testing.T) {
	t.Parallel()

	t.Run("saves a new name", func(t *testing.T) {
		t.Parallel()
		db := testDB(t)
		id := create(t, db, "Alice idle")

		body := serve(t, db, http.MethodPost, "/sessions/"+id+"/name", "name=Alice+wave").Body.String()

		if !strings.Contains(body, "Alice wave | Petshop") || !strings.Contains(body, "Saved.") {
			t.Errorf("POST /sessions/%s/name with name=Alice wave: body = %s, want the new title and \"Saved.\"", id, body)
		}
		if page := serve(t, db, http.MethodGet, "/sessions/"+id, "").Body.String(); !strings.Contains(page, "Alice wave") {
			t.Errorf("GET /sessions/%s after the rename: page = %s, want it to show \"Alice wave\"", id, page)
		}
	})

	t.Run("rejects an empty name", func(t *testing.T) {
		t.Parallel()
		db := testDB(t)
		id := create(t, db, "Alice idle")

		body := serve(t, db, http.MethodPost, "/sessions/"+id+"/name", "name=").Body.String()

		if !strings.Contains(body, "Enter a name.") {
			t.Errorf("POST /sessions/%s/name with an empty name: body = %s, want \"Enter a name.\"", id, body)
		}
	})
}

func TestSessionDelete(t *testing.T) {
	t.Parallel()
	db := testDB(t)
	id := create(t, db, "Alice idle")

	body := serve(t, db, http.MethodDelete, "/sessions/"+id, "").Body.String()
	for _, want := range []string{"data: selector #session-" + id, "data: mode remove"} {
		if !strings.Contains(body, want) {
			t.Errorf("DELETE /sessions/%s: body is missing %q, want Datastar to remove the tile:\n%s", id, want, body)
		}
	}
	if rec := serve(t, db, http.MethodGet, "/sessions/"+id, ""); rec.Code != http.StatusNotFound {
		t.Errorf("GET /sessions/%s after the delete = %d, want 404", id, rec.Code)
	}
}

func TestSessionPageNotFound(t *testing.T) {
	t.Parallel()
	db := testDB(t)
	for _, path := range []string{"/sessions/not-a-uuid", "/sessions/0193a7c0-0000-7000-8000-000000000000"} {
		if rec := serve(t, db, http.MethodGet, path, ""); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, rec.Code)
		}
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
