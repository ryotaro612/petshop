package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"uuid"

	"github.com/jmoiron/sqlx"
	"github.com/ryotaro612/petshop/errorpage"
	"github.com/ryotaro612/petshop/runpod"
	"github.com/starfederation/datastar-go/datastar"
)

// maxImageBytes matches the largest input image the Runpod models document.
const maxImageBytes = 20 << 20

// imageTypes are the input formats every offered model accepts.
var imageTypes = map[string]bool{"image/png": true, "image/jpeg": true, "image/webp": true}

// storedImage is a row of the images table. The content type is not stored:
// it is detected from data when the image is served.
type storedImage struct {
	ImageID string `db:"image_id"`
	Name    string `db:"name"`
	Data    []byte `db:"data"`
}

// NewImageUploadHandler stores the posted image and answers with the
// #image-preview fragment, which also sets $imageId.
func NewImageUploadHandler(db *sqlx.DB) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Read the upload before the response starts.
		img, problem := readImage(w, r)
		sse := datastar.NewSSE(w, r)
		if problem != "" {
			sse.PatchElementTempl(imagePreviewMessage(problem))
			return
		}
		if _, err := db.NamedExecContext(r.Context(),
			"INSERT INTO images (image_id, name, data) VALUES (:image_id, :name, :data)", img); err != nil {
			slog.Error("store image", "err", err)
			sse.PatchElementTempl(imagePreviewMessage("Could not store the image."))
			return
		}
		sse.PatchElementTempl(imagePreview(img.ImageID, img.Name))
	})
}

// readImage reads the form's "image" file, or returns a message for the user
// when it is missing, too large, or not a PNG, JPEG or WebP image.
func readImage(w http.ResponseWriter, r *http.Request) (storedImage, string) {
	const problem = "Choose a PNG, JPEG or WebP image of up to 20 MB."
	r.Body = http.MaxBytesReader(w, r.Body, maxImageBytes+1<<20)
	file, header, err := r.FormFile("image")
	if err != nil {
		return storedImage{}, problem
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxImageBytes+1))
	if err != nil || len(data) > maxImageBytes || !imageTypes[http.DetectContentType(data)] {
		return storedImage{}, problem
	}
	return storedImage{ImageID: uuid.NewV7().String(), Name: header.Filename, Data: data}, ""
}

// NewImageHandler serves a stored image at /images/{id}.
func NewImageHandler(db *sqlx.DB) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var img storedImage
		err := db.GetContext(r.Context(), &img,
			"SELECT image_id, name, data FROM images WHERE image_id = ?", r.PathValue("id"))
		if errors.Is(err, sql.ErrNoRows) {
			errorpage.Serve(w, r, http.StatusNotFound)
			return
		}
		if err != nil {
			slog.Error("load image", "err", err)
			errorpage.Serve(w, r, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", http.DetectContentType(img.Data))
		w.Write(img.Data)
	})
}

// NewEstimateHandler answers with the #estimate fragment for the model and
// duration in the request's Datastar signals: the durations the model allows
// and the estimated price. An unknown model or duration falls back to the
// first model and its shortest duration.
func NewEstimateHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var signals estimateSignals
		datastar.ReadSignals(r, &signals)
		model, duration := estimateChoice(signals)
		price, _ := model.Price(duration)
		datastar.NewSSE(w, r).PatchElementTempl(estimate(model, duration, price))
	})
}

// estimateSignals are $model and $duration. The duration arrives as a number
// at first and as a string once a <select> binds it, so it is kept raw.
type estimateSignals struct {
	Model    string          `json:"model"`
	Duration json.RawMessage `json:"duration"`
}

// estimateChoice resolves the signals to an offered model and one of its
// durations.
func estimateChoice(s estimateSignals) (runpod.Model, int) {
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
