package retouch_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/ryotaro612/petshop/project/illustration/retouch"
)

// remover is a BackgroundRemover that runs itself, so a test decides what
// "removing the background" returns.
type remover func(ctx context.Context, data []byte) ([]byte, error)

func (f remover) RemoveBackground(ctx context.Context, data []byte) ([]byte, error) {
	return f(ctx, data)
}

// unchanged returns its input, as if the image had no background.
var unchanged = remover(func(_ context.Context, data []byte) ([]byte, error) { return data, nil })

// failing fails like rembg without its model.
var failing = remover(func(context.Context, []byte) ([]byte, error) { return nil, errors.New("no model") })

// character is a 2x1 PNG whose left pixel is transparent background and
// right pixel the character, in c.
func character(t *testing.T, c color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	img.Set(1, 0, c)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// pixels decodes data and returns its pixels, left to right.
func pixels(t *testing.T, data []byte) []color.NRGBA {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("the result is not a PNG: %v", err)
	}
	var got []color.NRGBA
	for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
		got = append(got, color.NRGBAModel.Convert(img.At(x, 0)).(color.NRGBA))
	}
	return got
}

var (
	red     = color.NRGBA{255, 0, 0, 255}
	green   = color.NRGBA{0, 255, 0, 255}
	blue    = color.NRGBA{0, 0, 255, 255}
	cyan    = color.NRGBA{0, 255, 255, 255}
	magenta = color.NRGBA{255, 0, 255, 255}
	yellow  = color.NRGBA{255, 255, 0, 255}
)

func TestApplyWithoutEdits(t *testing.T) {
	t.Parallel()
	sut := retouch.Editor{Remover: unchanged}
	in := []byte("not even an image")

	got, err := sut.Apply(t.Context(), in, retouch.Edits{})

	if err != nil {
		t.Fatalf("Apply(no edits) = %v, want no error", err)
	}
	if !bytes.Equal(got.Data, in) || got.Key != (retouch.KeyColor{}) {
		t.Errorf("Apply(no edits) = %q, key %v; want the input unchanged and no key", got.Data, got.Key)
	}
}

func TestApplyFillPicksFarthestKey(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		character color.NRGBA
		want      color.NRGBA
	}{
		{name: "red character", character: red, want: cyan},
		{name: "green character", character: green, want: magenta},
		{name: "blue character", character: blue, want: yellow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			sut := retouch.Editor{Remover: unchanged}

			got, err := sut.Apply(t.Context(), character(t, tt.character), retouch.Edits{Fill: true})

			if err != nil {
				t.Fatalf("Apply(fill) = %v, want no error", err)
			}
			if got.Key != retouch.KeyColor(tt.want) {
				t.Errorf("Apply(fill) on a %v character: key = %v, want %v", tt.character, got.Key, tt.want)
			}
		})
	}
}

func TestApplyFillPaintsBackground(t *testing.T) {
	t.Parallel()
	sut := retouch.Editor{Remover: unchanged}

	got, err := sut.Apply(t.Context(), character(t, red), retouch.Edits{Fill: true})

	if err != nil {
		t.Fatalf("Apply(fill) = %v, want no error", err)
	}
	if px := pixels(t, got.Data); px[0] != cyan || px[1] != red {
		t.Errorf("Apply(fill) pixels = %v, want [%v %v]: the background keyed, the character kept", px, cyan, red)
	}
}

func TestApplyFillBlendsEdges(t *testing.T) {
	t.Parallel()
	sut := retouch.Editor{Remover: unchanged}
	halfRed := color.NRGBA{255, 0, 0, 128}

	got, err := sut.Apply(t.Context(), character(t, halfRed), retouch.Edits{Fill: true})

	if err != nil {
		t.Fatalf("Apply(fill) = %v, want no error", err)
	}
	// Half-opaque red over cyan: each channel weighs red by 128/255.
	if want := (color.NRGBA{128, 127, 127, 255}); pixels(t, got.Data)[1] != want {
		t.Errorf("Apply(fill) edge pixel = %v, want %v, opaque and blended into the key", pixels(t, got.Data)[1], want)
	}
}

func TestApplyFillRejectsNonImage(t *testing.T) {
	t.Parallel()
	sut := retouch.Editor{Remover: unchanged}

	_, err := sut.Apply(t.Context(), []byte("not an image"), retouch.Edits{Fill: true})

	if err == nil {
		t.Error("Apply(fill) on bytes that are not an image = nil error, want one")
	}
}

func TestApplyTransparent(t *testing.T) {
	t.Parallel()
	cutOut := character(t, red)
	sut := retouch.Editor{Remover: remover(func(context.Context, []byte) ([]byte, error) { return cutOut, nil })}

	got, err := sut.Apply(t.Context(), []byte("photo"), retouch.Edits{Transparent: true})

	if err != nil {
		t.Fatalf("Apply(transparent) = %v, want no error", err)
	}
	if !bytes.Equal(got.Data, cutOut) || got.Key != (retouch.KeyColor{}) {
		t.Errorf("Apply(transparent) = %d bytes, key %v; want the remover's %d bytes and no key", len(got.Data), got.Key, len(cutOut))
	}
}

func TestApplyTransparentFails(t *testing.T) {
	t.Parallel()
	sut := retouch.Editor{Remover: failing}

	_, err := sut.Apply(t.Context(), character(t, red), retouch.Edits{Transparent: true, Fill: true})

	if err == nil {
		t.Error("Apply(transparent, fill) with a failing remover = nil error, want one")
	}
}

func TestApplyTransparentThenFill(t *testing.T) {
	t.Parallel()
	sut := retouch.Editor{Remover: unchanged}

	got, err := sut.Apply(t.Context(), character(t, red), retouch.Edits{Transparent: true, Fill: true})

	if err != nil {
		t.Fatalf("Apply(transparent, fill) = %v, want no error", err)
	}
	if px := pixels(t, got.Data); px[0] != cyan || px[1] != red {
		t.Errorf("Apply(transparent, fill) pixels = %v, want [%v %v]", px, cyan, red)
	}
}

func TestKeyColorHex(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		key  retouch.KeyColor
		want string
	}{
		{name: "no fill", key: retouch.KeyColor{}, want: ""},
		{name: "cyan", key: retouch.KeyColor(cyan), want: "#00FFFF"},
		{name: "two digits per channel", key: retouch.KeyColor{R: 1, G: 2, B: 171, A: 255}, want: "#0102AB"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := tt.key.Hex()

			if got != tt.want {
				t.Errorf("KeyColor%v.Hex() = %q, want %q", tt.key, got, tt.want)
			}
		})
	}
}
