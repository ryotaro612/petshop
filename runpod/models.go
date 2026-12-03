package runpod

import "sort"

// Model is an image-to-video Public Endpoint. Prices are in USD and were taken
// from https://docs.runpod.io/public-endpoints/reference in December 2026;
// Runpod may change them, so the app shows them as estimates.
type Model struct {
	Slug string // the {model} in https://api.runpod.ai/v2/{model}/run
	Name string
	// prices maps each allowed duration in seconds to its price.
	prices map[int]float64
	Note   string
}

// Durations returns the allowed durations in seconds, shortest first.
func (m Model) Durations() []int {
	ds := make([]int, 0, len(m.prices))
	for d := range m.prices {
		ds = append(ds, d)
	}
	sort.Ints(ds)
	return ds
}

// Price returns the estimated price of a video of the given length, and false
// if the model does not offer that length.
func (m Model) Price(seconds int) (float64, bool) {
	p, ok := m.prices[seconds]
	return p, ok
}

// perSecond prices every whole second from min to max at rate.
func perSecond(rate float64, min, max int) map[int]float64 {
	prices := make(map[int]float64, max-min+1)
	for s := min; s <= max; s++ {
		prices[s] = rate * float64(s)
	}
	return prices
}

// Models lists the image-to-video models the app offers. Only models whose
// content check can be turned off (enable_safety_checker) and that have been
// tried with a real request are offered; clips longer than needed are trimmed
// after generation.
func Models() []Model {
	return []Model{
		{
			Slug:   "wan-2-5",
			Name:   "WAN 2.5 (720p)",
			prices: perSecond(0.10, 3, 10),
			Note:   "Shortest clips (3 s); generates audio as well. Follows the image's aspect ratio.",
		},
	}
}

// ModelBySlug returns the model with the given slug, and false if the app
// does not offer it.
func ModelBySlug(slug string) (Model, bool) {
	for _, m := range Models() {
		if m.Slug == slug {
			return m, true
		}
	}
	return Model{}, false
}
