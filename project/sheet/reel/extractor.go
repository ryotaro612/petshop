package reel

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
)

// Tools are the external commands that take a video apart.
type Tools struct {
	// FFmpeg writes a video's frames as PNG files with the background keyed
	// out, and FFprobe, which comes with it, reads the video's frame rate
	// and size.
	FFmpeg, FFprobe string
}

// Extractor cuts out the frames of requested videos in the background, so
// the user can leave the page, and resumes after a restart from the
// requests in the database (S4.2).
type Extractor struct {
	frames Store
	tools  Tools
	logger *slog.Logger
}

// NewExtractor returns an Extractor that works on the videos in db with
// tools and keeps their frames' files in dir, the folder the Store that
// serves them reads.
func NewExtractor(db *sqlx.DB, logger *slog.Logger, tools Tools, dir string) Extractor {
	return Extractor{frames: NewStore(db, logger, dir), tools: tools, logger: logger}
}

// Run looks for requested videos every interval until ctx is canceled.
func (e Extractor) Run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		e.Poll(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Poll cuts out the frames of each requested video that is not done, one
// video at a time. A failure is logged with its cause, and the video is
// marked as failed until the user tries again.
func (e Extractor) Poll(ctx context.Context) {
	ids, err := e.frames.pending(ctx)
	if err != nil {
		return
	}
	for _, id := range ids {
		if err := e.extract(ctx, id); err != nil && ctx.Err() == nil {
			e.logger.ErrorContext(ctx, "extract frames", "video", id, "err", err)
			e.frames.fail(ctx, id)
		}
	}
}

// extract takes the video's frames out with ffmpeg, which makes the chroma
// key background of step 2 transparent (S4.2), and keeps them in the cache.
func (e Extractor) extract(ctx context.Context, videoID string) error {
	video, err := e.frames.video(ctx, videoID)
	if err != nil {
		return err
	}
	// Inside the cache folder, so moving the frames into the cache is a
	// rename on one file system.
	if err := os.MkdirAll(e.frames.dir, 0o700); err != nil {
		return err
	}
	dir, err := os.MkdirTemp(e.frames.dir, "extracting-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	out, file, first := filepath.Join(dir, "out"), filepath.Join(dir, "video.mp4"), filepath.Join(dir, "first.png")
	if err := os.WriteFile(file, video, 0o600); err != nil {
		return err
	}
	if err := os.Mkdir(out, 0o700); err != nil {
		return err
	}
	fps, size, err := e.probe(ctx, file)
	if err != nil {
		return err
	}
	// The key is read from the video's first frame, not taken from step 2's
	// fill: the video model shifts the color (a #00FF00 fill came back as
	// #1DE61C), and the nearer the key, the cleaner the edges.
	if output, err := exec.CommandContext(ctx, e.tools.FFmpeg, "-v", "error", "-i", file, "-frames:v", "1", first).CombinedOutput(); err != nil {
		return fmt.Errorf("ffmpeg: %w: %s", err, tail(string(output)))
	}
	data, err := os.ReadFile(first)
	if err != nil {
		return fmt.Errorf("ffmpeg wrote no first frame: %w", err)
	}
	key, err := background(data)
	if err != nil {
		return err
	}
	// Every frame at the video's own rate, numbered from 00001 (S4.1).
	if output, err := exec.CommandContext(ctx, e.tools.FFmpeg, "-v", "error", "-i", file, "-vf", keyFilter(key), filepath.Join(out, "%05d.png")).CombinedOutput(); err != nil {
		return fmt.Errorf("ffmpeg: %w: %s", err, tail(string(output)))
	}
	names, err := pngs(out)
	if err != nil || len(names) == 0 {
		return fmt.Errorf("ffmpeg wrote no frames: %v", err)
	}
	boxes := make([]image.Rectangle, len(names))
	for i, name := range names {
		data, err := os.ReadFile(filepath.Join(out, name))
		if err != nil {
			return err
		}
		if boxes[i], err = opaque(data); err != nil {
			return fmt.Errorf("ffmpeg wrote a frame that is not a PNG: %w", err)
		}
	}
	// The files go into the cache before the database says they are there,
	// so a frame the database knows always has its file, unless the cache
	// was cleared since.
	if err := e.frames.keep(ctx, videoID, out); err != nil {
		return err
	}
	return e.frames.record(ctx, videoID, fps, size, boxes)
}

// keyFilter is the ffmpeg filter that makes key transparent. The similarity
// (0.13) and blend (0.06) were chosen on a real WAN 2.5 video. The video's
// compression also smears the key into the character's outline, which
// chromakey leaves opaque, so unmix takes it out afterwards (S4.3).
func keyFilter(key color.NRGBA) string {
	return fmt.Sprintf("chromakey=0x%02X%02X%02X:0.13:0.06", key.R, key.G, key.B) + unmix(key) + ",format=rgba"
}

// tintTolerance is how far a pixel may lean toward the key before unmix
// treats it as mixed with the key, so the character's own cool or warm
// shades stay as they are.
const tintTolerance = 8

// unmix is the ffmpeg filter that takes what is left of key out of each
// pixel, for a key of any color; ffmpeg's despill knows only green and blue,
// and left a blue line around a character on a cyan key. A pixel's share of
// the key is how far its channels that are high in the key stand above the
// others, against how far they do in the key itself: that share of the key
// is subtracted, and the pixel becomes transparent by as much. It is empty
// for a key without a tint.
func unmix(key color.NRGBA) string {
	values := [3]int{int(key.R), int(key.G), int(key.B)}
	planes := [3]string{"r(X,Y)", "g(X,Y)", "b(X,Y)"}
	middle := (slices.Max(values[:]) + slices.Min(values[:])) / 2
	var high, low []string
	keyHigh, keyLow := 255, 0
	for i, value := range values {
		if value > middle {
			high, keyHigh = append(high, planes[i]), min(keyHigh, value)
		} else {
			low, keyLow = append(low, planes[i]), max(keyLow, value)
		}
	}
	if len(high) == 0 || keyHigh-keyLow <= tintTolerance {
		return ""
	}
	share := fmt.Sprintf("min(1,max(0,%s-%s-%d)/%d)",
		nest("min", high), nest("max", low), tintTolerance, keyHigh-keyLow-tintTolerance)
	filter := ",format=gbrap,geq="
	for i, name := range []string{"r", "g", "b"} {
		// The division restores the character's own color, which the key
		// diluted; its floor keeps a pixel that is almost all key finite.
		filter += fmt.Sprintf("%s='clip((%s-%s*%d)/max(1-%s,0.05),0,255)':", name, planes[i], share, values[i], share)
	}
	return filter + fmt.Sprintf("a='alpha(X,Y)*(1-%s)'", share)
}

// nest folds ffmpeg's two-argument min or max over one or two expressions.
func nest(function string, expressions []string) string {
	if len(expressions) == 1 {
		return expressions[0]
	}
	return function + "(" + strings.Join(expressions, ",") + ")"
}

// background returns the flat color around the edge of the frame in the PNG,
// the chroma key that step 2 filled the image's background with. It is the
// median of the edge's pixels, so a character that touches the edge does not
// change it. A frame whose edge is not mostly one saturated color has no key
// to remove, which is an error: a gray or white key would also remove the
// character's unsaturated colors.
func background(data []byte) (color.NRGBA, error) {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return color.NRGBA{}, fmt.Errorf("ffmpeg wrote a first frame that is not a PNG: %w", err)
	}
	b := img.Bounds()
	var edge []color.NRGBA
	at := func(x, y int) {
		edge = append(edge, color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA))
	}
	for x := b.Min.X; x < b.Max.X; x++ {
		at(x, b.Min.Y)
		at(x, b.Max.Y-1)
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		at(b.Min.X, y)
		at(b.Max.X-1, y)
	}
	median := func(channel func(color.NRGBA) uint8) uint8 {
		values := make([]uint8, len(edge))
		for i, c := range edge {
			values[i] = channel(c)
		}
		slices.Sort(values)
		return values[len(values)/2]
	}
	key := color.NRGBA{
		R: median(func(c color.NRGBA) uint8 { return c.R }),
		G: median(func(c color.NRGBA) uint8 { return c.G }),
		B: median(func(c color.NRGBA) uint8 { return c.B }),
		A: 255,
	}
	near := func(a, b uint8) bool { return max(a, b)-min(a, b) <= 24 }
	flat := 0
	for _, c := range edge {
		if near(c.R, key.R) && near(c.G, key.G) && near(c.B, key.B) {
			flat++
		}
	}
	if flat*2 < len(edge) || max(key.R, key.G, key.B)-min(key.R, key.G, key.B) < 96 {
		return color.NRGBA{}, fmt.Errorf("the video's background is not a flat chroma key color: #%02X%02X%02X covers %d of %d edge pixels", key.R, key.G, key.B, flat, len(edge))
	}
	return key, nil
}

// probe returns the video's frame rate and frame size.
func (e Extractor) probe(ctx context.Context, file string) (fps float64, size image.Point, err error) {
	output, err := exec.CommandContext(ctx, e.tools.FFprobe, "-v", "error", "-select_streams", "v:0",
		"-show_entries", "stream=width,height,r_frame_rate", "-of", "csv=p=0", file).Output()
	if err != nil {
		return 0, image.Point{}, fmt.Errorf("ffprobe: %w", err)
	}
	// "780,1182,24/1"
	fields := strings.Split(strings.TrimSpace(string(output)), ",")
	if len(fields) != 3 {
		return 0, image.Point{}, fmt.Errorf("ffprobe: unexpected answer %q", output)
	}
	rate := strings.SplitN(fields[2], "/", 2)
	num, _ := strconv.ParseFloat(rate[0], 64)
	den := 1.0
	if len(rate) == 2 {
		den, _ = strconv.ParseFloat(rate[1], 64)
	}
	size.X, _ = strconv.Atoi(fields[0])
	size.Y, _ = strconv.Atoi(fields[1])
	if num <= 0 || den <= 0 || size.X <= 0 || size.Y <= 0 {
		return 0, image.Point{}, fmt.Errorf("ffprobe: unexpected answer %q", output)
	}
	return num / den, size, nil
}

// pngs returns the names of the PNG files in dir, in frame order.
func pngs(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".png") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	return names, nil
}

// opaque returns the smallest rectangle that holds every pixel of the PNG
// that is not fully transparent, empty for a transparent frame.
func opaque(data []byte) (image.Rectangle, error) {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return image.Rectangle{}, err
	}
	rgba := image.NewNRGBA(img.Bounds())
	draw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, draw.Src)
	var box image.Rectangle
	b := rgba.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		row := rgba.Pix[(y-b.Min.Y)*rgba.Stride:]
		for x := 0; x < b.Dx(); x++ {
			if row[x*4+3] != 0 {
				box = box.Union(image.Rect(b.Min.X+x, y, b.Min.X+x+1, y+1))
			}
		}
	}
	return box, nil
}

// tail is the end of a command's output, enough to see its error.
func tail(s string) string {
	if len(s) > 500 {
		return s[len(s)-500:]
	}
	return s
}
