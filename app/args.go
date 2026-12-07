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
	// FakeRunpod is the MP4 a fake Runpod returns for every video; empty uses the real Runpod and R2.
	FakeRunpod string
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
	flags.StringVar(&c.R2.Bucket, "r2-bucket", "", "Cloudflare R2 bucket that step 3's images are uploaded to for Runpod (required unless -fake-runpod)")
	flags.StringVar(&c.FakeRunpod, "fake-runpod", "", "path to an MP4 that a fake Runpod returns for every video; the balance and R2 are faked too, so no secret is needed (make dev passes one)")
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
	if c.R2.Bucket == "" && c.FakeRunpod == "" {
		return fail(fmt.Errorf("-r2-bucket must be set unless -fake-runpod is; make run passes R2_BUCKET"))
	}
	// The fakes take the place of Runpod and R2, so nothing needs a secret.
	if c.FakeRunpod != "" {
		return c, nil
	}
	for _, name := range []string{"RUNPOD_API_KEY", "R2_ACCOUNT_ID", "R2_ACCESS_KEY_ID", "R2_SECRET_ACCESS_KEY"} {
		if getenv(name) == "" {
			err := fmt.Errorf("%s is not set; set it in the environment before make run, or use make dev, which needs no secret", name)
			fmt.Fprintln(output, err)
			return Config{}, err
		}
	}
	c.RunpodAPIKey, c.R2.AccountID, c.R2.KeyID, c.R2.Secret = getenv("RUNPOD_API_KEY"), getenv("R2_ACCOUNT_ID"), getenv("R2_ACCESS_KEY_ID"), getenv("R2_SECRET_ACCESS_KEY")
	return c, nil
}
