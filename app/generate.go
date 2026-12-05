package app

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/ryotaro612/petshop/runpod"
	"github.com/starfederation/datastar-go/datastar"
)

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
