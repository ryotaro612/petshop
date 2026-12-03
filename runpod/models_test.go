package runpod

import (
	"math"
	"slices"
	"testing"
)

func TestModels(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	for _, m := range Models() {
		t.Run(m.Slug, func(t *testing.T) {
			t.Parallel()
			ds := m.Durations()
			if len(ds) == 0 || !slices.IsSorted(ds) {
				t.Errorf("Durations() = %v, want a non-empty ascending list", ds)
			}
			for _, d := range ds {
				if p, ok := m.Price(d); !ok || p <= 0 {
					t.Errorf("Price(%d) = %v, %v; want a positive price", d, p, ok)
				}
			}
		})
		if seen[m.Slug] {
			t.Errorf("slug %q listed twice", m.Slug)
		}
		seen[m.Slug] = true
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
		{name: "per-second model", slug: "wan-2-5", seconds: 3, want: 0.15, wantOK: true},
		{name: "fixed lengths", slug: "wan-2-2-i2v-720", seconds: 8, want: 0.48, wantOK: true},
		{name: "length the model does not offer", slug: "wan-2-2-i2v-720", seconds: 2, wantOK: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			m, ok := ModelBySlug(tt.slug)
			if !ok {
				t.Fatalf("ModelBySlug(%q) found nothing", tt.slug)
			}
			got, ok := m.Price(tt.seconds)
			if ok != tt.wantOK || math.Abs(got-tt.want) > 1e-9 {
				t.Errorf("Price(%d) = %v, %v; want %v, %v", tt.seconds, got, ok, tt.want, tt.wantOK)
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
