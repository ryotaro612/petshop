package app

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/ryotaro612/petshop/db"
)

func TestEstimateChoice(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		signals      string
		wantModel    string
		wantDuration int
	}{
		{name: "keeps a valid number", signals: `{"model": "wan-2-5", "duration": 4}`, wantModel: "wan-2-5", wantDuration: 4},
		{name: "accepts the string a select binds", signals: `{"model": "wan-2-5", "duration": "8"}`, wantModel: "wan-2-5", wantDuration: 8},
		{name: "falls back to the shortest allowed duration", signals: `{"model": "wan-2-5", "duration": 2}`, wantModel: "wan-2-5", wantDuration: 3},
		{name: "falls back to the first model", signals: `{"model": "unknown", "duration": 4}`, wantModel: "wan-2-5", wantDuration: 4},
		{name: "survives missing signals", signals: ``, wantModel: "wan-2-5", wantDuration: 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var signals estimateSignals
			json.Unmarshal([]byte(tt.signals), &signals)
			model, duration := estimateChoice(signals)
			if model.Slug != tt.wantModel || duration != tt.wantDuration {
				t.Errorf("estimateChoice(%q) = %s, %d; want %s, %d", tt.signals, model.Slug, duration, tt.wantModel, tt.wantDuration)
			}
		})
	}
}

func TestNewEstimateHandler(t *testing.T) {
	t.Parallel()
	req := httptest.NewRequest(http.MethodGet, `/generate/estimate?datastar={"model":"wan-2-5","duration":"8"}`, nil).WithContext(t.Context())
	rec := httptest.NewRecorder()
	NewEstimateHandler().ServeHTTP(rec, req)
	body := rec.Body.String()
	for _, want := range []string{`id="estimate"`, `data-signals:duration="8"`, `value="3"`, `value="8" selected`, "Estimated cost: $0.80"} {
		if !strings.Contains(body, want) {
			t.Errorf("body is missing %q:\n%s", want, body)
		}
	}
}

func testDB(t *testing.T) *sqlx.DB {
	t.Helper()
	db, err := db.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func pngBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// upload posts content as the form's "image" file.
func upload(t *testing.T, h http.Handler, name string, content []byte) string {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("image", name)
	if err != nil {
		t.Fatal(err)
	}
	part.Write(content)
	form.Close()
	req := httptest.NewRequest(http.MethodPost, "/generate/image", &body).WithContext(t.Context())
	req.Header.Set("Content-Type", form.FormDataContentType())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Body.String()
}

func TestImageUpload(t *testing.T) {
	t.Parallel()

	t.Run("stores a PNG and serves it back", func(t *testing.T) {
		t.Parallel()
		db := testDB(t)
		data := pngBytes(t)
		body := upload(t, NewImageUploadHandler(db), "girl.png", data)
		m := regexp.MustCompile(`src="/images/([0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12})"`).FindStringSubmatch(body)
		if m == nil || !strings.Contains(body, `data-signals:image-id="&#39;`+m[1]+`&#39;"`) {
			t.Fatalf("no preview with the image id:\n%s", body)
		}

		rec := httptest.NewRecorder()
		mux := http.NewServeMux()
		mux.Handle("GET /images/{id}", NewImageHandler(db))
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/images/"+m[1], nil).WithContext(t.Context()))
		if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" || !bytes.Equal(rec.Body.Bytes(), data) {
			t.Errorf("GET /images/%s = %d %q, %d bytes; want 200 image/png with the uploaded bytes", m[1], rec.Code, rec.Header().Get("Content-Type"), rec.Body.Len())
		}
	})

	t.Run("rejects a file that is not an image", func(t *testing.T) {
		t.Parallel()
		body := upload(t, NewImageUploadHandler(testDB(t)), "notes.txt", []byte("hello"))
		if !strings.Contains(body, "Choose a PNG, JPEG or WebP image") || strings.Contains(body, "<img") {
			t.Errorf("body = %s, want the format message and no preview", body)
		}
	})

	t.Run("answers 404 for an unknown image", func(t *testing.T) {
		t.Parallel()
		rec := httptest.NewRecorder()
		mux := http.NewServeMux()
		mux.Handle("GET /images/{id}", NewImageHandler(testDB(t)))
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/images/missing", nil).WithContext(t.Context()))
		if rec.Code != http.StatusNotFound {
			t.Errorf("status = %d, want 404", rec.Code)
		}
	})
}
