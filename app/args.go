package app

import (
	"flag"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/ryotaro612/petshop/r2"
)

// Config holds the settings read from the command line and the environment.
type Config struct {
	LogLevel slog.Level
	Port     int
	DBPath   string
	// RembgPath is the rembg command used to remove backgrounds.
	RembgPath string
	// FFmpegPath is the ffmpeg command that takes the sound and the frames out of videos.
	FFmpegPath string
	// FFprobePath is the ffprobe command that reads a video's frame rate and size.
	FFprobePath string
	// RunpodAPIKey comes from RUNPOD_API_KEY, never from a flag, which ps would show.
	RunpodAPIKey string
	// FakeVideo is the MP4 the fake Runpod returns for every video. Unless it is empty, the app fakes
	// Runpod and R2, and Config holds no secret; empty uses the real ones.
	FakeVideo string
	// R2 is the bucket step 3 uploads images to for Runpod (-r2-bucket), with its account and token from the environment.
	R2 r2.Config
	// ShutdownDeadline bounds work in progress after Ctrl-C; air waits a little longer (kill_delay in .air.toml).
	ShutdownDeadline time.Duration
	// VideoPollInterval is how often the app asks Runpod about running videos.
	VideoPollInterval time.Duration
	// FramePollInterval is how often the app looks for videos whose frames step 4 asked for.
	FramePollInterval time.Duration
	// FakeQueued is how long a job of the fake Runpod waits in its queue, so the page shows that state.
	FakeQueued time.Duration
	// FakeRunning is how long a job of the fake Runpod then runs.
	FakeRunning time.Duration
}

// ParseArgs reads the flags and, through getenv, the environment; it writes errors and usage to output.
func ParseArgs(args []string, getenv func(string) string, output io.Writer) (Config, error) {
	// The durations have no flag: nothing has needed to change them at start.
	c := Config{ShutdownDeadline: 30 * time.Second, VideoPollInterval: 5 * time.Second, FramePollInterval: 2 * time.Second,
		FakeQueued: 5 * time.Second, FakeRunning: 10 * time.Second}
	flags := flag.NewFlagSet("petshop", flag.ContinueOnError)
	flags.SetOutput(output)
	flags.TextVar(&c.LogLevel, "log-level", slog.LevelInfo, "logging level: debug, info, warn or error")
	flags.IntVar(&c.Port, "port", 8790, "port to listen on at 127.0.0.1")
	flags.StringVar(&c.DBPath, "db", "petshop.sqlite", "path to the SQLite file, created if it does not exist")
	flags.StringVar(&c.RembgPath, "rembg", ".venv/bin/rembg", "path to the rembg command (make dev and make run install it there)")
	flags.StringVar(&c.FFmpegPath, "ffmpeg", "ffmpeg", "path to the ffmpeg command, which removes a video's sound and takes its frames out, or its name on the PATH")
	flags.StringVar(&c.FFprobePath, "ffprobe", "ffprobe", "path to the ffprobe command, which comes with ffmpeg, or its name on the PATH")
	flags.StringVar(&c.R2.Bucket, "r2-bucket", "", "Cloudflare R2 bucket that step 3's images are uploaded to for Runpod; without it, or without one of RUNPOD_API_KEY, R2_ACCOUNT_ID, R2_ACCESS_KEY_ID and R2_SECRET_ACCESS_KEY in the environment, Runpod and R2 are faked")
	flags.StringVar(&c.FakeVideo, "fake-video", "", "path to an MP4; giving it fakes Runpod and R2 even when the bucket and the secrets are given, and the fake Runpod returns it for every video. When they are faked without it, the video is tmp/fake-video.mp4, which make dev and make run make")
	if err := flags.Parse(args); err != nil {
		return Config{}, err
	}
	fail := func(err error) (Config, error) {
		fmt.Fprintln(output, err)
		flags.Usage()
		return Config{}, err
	}
	if flags.NArg() > 0 {
		return fail(fmt.Errorf("unexpected arguments: %v", flags.Args()))
	}
	if c.Port < 1 || c.Port > 65535 {
		return fail(fmt.Errorf("invalid port %d: must be 1-65535", c.Port))
	}
	// An empty -db would make SQLite open a temporary database.
	for _, path := range [][2]string{{"db", c.DBPath}, {"rembg", c.RembgPath}, {"ffmpeg", c.FFmpegPath}, {"ffprobe", c.FFprobePath}} {
		if path[1] == "" {
			return fail(fmt.Errorf("-%s must not be empty", path[0]))
		}
	}
	// Runpod and R2 are real only when everything they need is given and
	// -fake-video is not: Runpod cannot download an image from a fake R2 on
	// 127.0.0.1, so one fake means both.
	missing := c.R2.Bucket == ""
	for _, name := range []string{"RUNPOD_API_KEY", "R2_ACCOUNT_ID", "R2_ACCESS_KEY_ID", "R2_SECRET_ACCESS_KEY"} {
		missing = missing || getenv(name) == ""
	}
	// Without -fake-video, the fakes serve the sample that make dev and make run make.
	if missing && c.FakeVideo == "" {
		c.FakeVideo = "tmp/fake-video.mp4"
	}
	if c.FakeVideo != "" {
		return c, nil
	}
	c.RunpodAPIKey, c.R2.AccountID, c.R2.KeyID, c.R2.Secret = getenv("RUNPOD_API_KEY"), getenv("R2_ACCOUNT_ID"), getenv("R2_ACCESS_KEY_ID"), getenv("R2_SECRET_ACCESS_KEY")
	return c, nil
}
