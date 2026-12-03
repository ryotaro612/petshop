package app

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/ryotaro612/petshop/runpod"
)

// maxImageBytes matches the largest input image the Runpod models document.
const maxImageBytes = 20 << 20

// imageTypes are the input formats every offered model accepts.
var imageTypes = map[string]bool{"image/png": true, "image/jpeg": true, "image/webp": true}

// NewImageUploadHandler stores the image posted by the Video Generation form
// and answers with the #image-preview fragment, which also sets $imageId.
func NewImageUploadHandler(db *sql.DB) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		r.Body = http.MaxBytesReader(w, r.Body, maxImageBytes+1<<20)
		file, header, err := r.FormFile("image")
		if err != nil {
			imagePreviewMessage("Choose a PNG, JPEG or WebP image of up to 20 MB.").Render(r.Context(), w)
			return
		}
		defer file.Close()
		data, err := io.ReadAll(io.LimitReader(file, maxImageBytes+1))
		if err != nil || len(data) > maxImageBytes {
			imagePreviewMessage("Choose a PNG, JPEG or WebP image of up to 20 MB.").Render(r.Context(), w)
			return
		}
		contentType := http.DetectContentType(data)
		if !imageTypes[contentType] {
			imagePreviewMessage("Choose a PNG, JPEG or WebP image of up to 20 MB.").Render(r.Context(), w)
			return
		}
		id := newID()
		if _, err := db.ExecContext(r.Context(),
			"INSERT INTO images (id, name, content_type, data) VALUES (?, ?, ?, ?)",
			id, header.Filename, contentType, data); err != nil {
			slog.Error("store image", "err", err)
			imagePreviewMessage("Could not store the image.").Render(r.Context(), w)
			return
		}
		imagePreview(id, header.Filename).Render(r.Context(), w)
	})
}

// NewImageHandler serves a stored image at /images/{id}.
func NewImageHandler(db *sql.DB) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var contentType string
		var data []byte
		err := db.QueryRowContext(r.Context(),
			"SELECT content_type, data FROM images WHERE id = ?", r.PathValue("id")).Scan(&contentType, &data)
		if errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			slog.Error("load image", "err", err)
			http.Error(w, "could not load the image", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", contentType)
		w.Write(data)
	})
}

// NewEstimateHandler answers with the #estimate fragment for the model and
// duration in the request's Datastar signals: the durations the model allows
// and the estimated price. An unknown model or duration falls back to the
// first model and its shortest duration.
func NewEstimateHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		model, duration := estimateChoice(r.URL.Query().Get("datastar"))
		price, _ := model.Price(duration)
		estimate(model, duration, price).Render(r.Context(), w)
	})
}

// estimateChoice reads $model and $duration from Datastar's signals. The
// duration arrives as a number at first and as a string once a <select>
// binds it, so both are accepted.
func estimateChoice(signals string) (runpod.Model, int) {
	var s struct {
		Model    string          `json:"model"`
		Duration json.RawMessage `json:"duration"`
	}
	json.Unmarshal([]byte(signals), &s)
	model, ok := runpod.ModelBySlug(s.Model)
	if !ok {
		model = runpod.Models()[0]
	}
	var raw string
	if json.Unmarshal(s.Duration, &raw) != nil {
		raw = string(s.Duration)
	}
	duration, err := strconv.Atoi(raw)
	if _, ok := model.Price(duration); err != nil || !ok {
		duration = model.Durations()[0]
	}
	return model, duration
}

func newID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}
