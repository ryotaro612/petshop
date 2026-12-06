package reel

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
)

// Tools are the external commands that take a video apart.
type Tools struct {
	// FFmpeg writes a video's frames as PNG files, and FFprobe, which comes
	// with it, reads the video's frame rate and size.
	FFmpeg, FFprobe string
	// Rembg cuts the character out of a folder of frames.
	Rembg string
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
// tools.
func NewExtractor(db *sqlx.DB, logger *slog.Logger, tools Tools) Extractor {
	return Extractor{frames: NewStore(db, logger), tools: tools, logger: logger}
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
// video at a time, since rembg uses every core. A failure is logged with its
// cause, and the video is marked as failed until the user tries again.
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

// extract takes the video's frames out with ffmpeg and cuts the character
// out of those not stored yet with rembg, storing each as rembg writes it.
func (e Extractor) extract(ctx context.Context, videoID string) error {
	video, err := e.frames.video(ctx, videoID)
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "petshop-frames-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	in, out, file := filepath.Join(dir, "in"), filepath.Join(dir, "out"), filepath.Join(dir, "video.mp4")
	if err := os.WriteFile(file, video, 0o600); err != nil {
		return err
	}
	if err := os.Mkdir(in, 0o700); err != nil {
		return err
	}
	if err := os.Mkdir(out, 0o700); err != nil {
		return err
	}
	fps, size, err := e.probe(ctx, file)
	if err != nil {
		return err
	}
	// Every frame at the video's own rate, numbered from 00001 (S4.1).
	if output, err := exec.CommandContext(ctx, e.tools.FFmpeg, "-v", "error", "-i", file, filepath.Join(in, "%05d.png")).CombinedOutput(); err != nil {
		return fmt.Errorf("ffmpeg: %w: %s", err, output)
	}
	names, err := pngs(in)
	if err != nil || len(names) == 0 {
		return fmt.Errorf("ffmpeg wrote no frames: %v", err)
	}
	if err := e.frames.describe(ctx, videoID, len(names), fps, size); err != nil {
		return err
	}
	done, err := e.frames.stored(ctx, videoID)
	if err != nil {
		return err
	}
	for _, name := range names {
		if done[index(name)] {
			os.Remove(filepath.Join(in, name))
		}
	}
	// One rembg process for the folder loads the model once; -dc removes the
	// background color fringe from soft edges (S4.3).
	// rembg stops with this function, however it returns, so a failure
	// while storing does not leave it running on every core.
	run, stop := context.WithCancel(ctx)
	defer stop()
	cmd := exec.CommandContext(run, e.tools.Rembg, "p", "-dc", in, out)
	var output bytes.Buffer
	cmd.Stdout, cmd.Stderr = &output, &output
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("rembg: %w", err)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case err := <-exited:
			if err != nil {
				return fmt.Errorf("rembg: %w: %s", err, tail(output.String()))
			}
			return e.store(ctx, videoID, out, false)
		case <-ticker.C:
			if err := e.store(ctx, videoID, out, true); err != nil {
				stop()
				<-exited
				return err
			}
		}
	}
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

// store keeps the cut-out frames rembg has written to dir and removes their
// files. While rembg runs, a file may be half-written: it leaves the newest
// file, and any file that does not decode yet, for a later pass. Once rembg
// has exited, a file that does not decode is an error.
func (e Extractor) store(ctx context.Context, videoID, dir string, running bool) error {
	names, err := pngs(dir)
	if err != nil {
		return err
	}
	if running && len(names) > 0 {
		names = names[:len(names)-1]
	}
	for _, name := range names {
		path := filepath.Join(dir, name)
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		box, err := opaque(data)
		if err != nil && running {
			continue
		}
		if err != nil {
			return fmt.Errorf("rembg wrote a frame that is not a PNG: %w", err)
		}
		if err := e.frames.add(ctx, videoID, index(name), data, box); err != nil {
			return err
		}
		os.Remove(path)
	}
	return nil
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

// index is the frame index, from 0, of a file ffmpeg numbered from 00001.
func index(name string) int {
	n, _ := strconv.Atoi(strings.TrimSuffix(name, ".png"))
	return n - 1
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
