package runpod

import (
	"math"
	"slices"
	"testing"
)

func TestModels(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	for _, sut := range Models() {
		t.Run(sut.Slug, func(t *testing.T) {
			t.Parallel()
			ds := sut.Durations()
			if len(ds) == 0 || !slices.IsSorted(ds) {
				t.Errorf("%s: Durations() = %v, want a non-empty ascending list", sut.Slug, ds)
			}
			for _, d := range ds {
				if p, ok := sut.Price(d); !ok || p <= 0 {
					t.Errorf("%s: Price(%d) = %v, %v; want a positive price", sut.Slug, d, p, ok)
				}
			}
		})
		if seen[sut.Slug] {
			t.Errorf("Models() lists slug %q twice", sut.Slug)
		}
		seen[sut.Slug] = true
	}
}

func TestModelPrice(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		slug    string
		seconds int
		want    float64
		wantOK  bool
	}{
		{name: "shortest length", slug: "wan-2-5", seconds: 3, want: 0.30, wantOK: true},
		{name: "longest length", slug: "wan-2-5", seconds: 10, want: 1.00, wantOK: true},
		{name: "length the model does not offer", slug: "wan-2-5", seconds: 2, wantOK: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			sut, ok := ModelBySlug(tt.slug)
			if !ok {
				t.Fatalf("ModelBySlug(%q) found nothing", tt.slug)
			}
			got, ok := sut.Price(tt.seconds)
			if ok != tt.wantOK || math.Abs(got-tt.want) > 1e-9 {
				t.Errorf("%s: Price(%d) = %v, %v; want %v, %v", tt.slug, tt.seconds, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func TestModelBySlugUnknown(t *testing.T) {
	t.Parallel()
	if _, ok := ModelBySlug("unknown"); ok {
		t.Error("ModelBySlug(\"unknown\") found a model")
	}
}
