package create

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ryotaro612/petshop/db"
	"github.com/ryotaro612/petshop/project"
)

// serve sends one request through a mux with step 1's routes, as the app
// registers them, on a new database.
func serve(t *testing.T, method, target, form string) *httptest.ResponseRecorder {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	req := httptest.NewRequest(method, target, strings.NewReader(form)).WithContext(t.Context())
	if form != "" {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	rec := httptest.NewRecorder()
	sut := http.NewServeMux()
	sut.Handle("GET /projects/new", NewPageHandler())
	sut.Handle("POST /projects", NewSubmitHandler(project.NewStore(conn, slog.New(slog.DiscardHandler))))
	sut.ServeHTTP(rec, req)
	return rec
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
			body := serve(t, http.MethodPost, "/projects", tt.form).Body.String()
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
