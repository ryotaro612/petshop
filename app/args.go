package app

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
)

// Config holds the settings read from the command line and the environment.
type Config struct {
	LogLevel slog.Level
	Port     int
	DBPath   string
	// RembgPath is the rembg command used to remove backgrounds.
	RembgPath string
	// FFmpegPath is the ffmpeg command used to take the sound and the frames
	// out of videos, and
	// FFprobePath the ffprobe command that comes with it, which reads a
	// video's frame rate and size.
	FFmpegPath  string
	FFprobePath string
	// RunpodAPIKey comes from RUNPOD_API_KEY, which the caller sets in the
	// environment (see README.md); never from a flag, which would show it in
	// ps. It is not read with FakeRunpod.
	RunpodAPIKey string
	// FakeRunpod is the MP4 a fake Runpod returns for every video. With it,
	// the app also fakes Runpod's balance and R2, so it sends nothing outside
	// and needs no secret; empty uses the real Runpod and R2.
	FakeRunpod string
	// R2Bucket is the Cloudflare R2 bucket step 3 lends images to Runpod from.
	R2Bucket string
	// R2 holds the R2 account and API token, from R2_ACCOUNT_ID,
	// R2_ACCESS_KEY_ID and R2_SECRET_ACCESS_KEY, which the caller sets like the
	// Runpod key.
	R2 R2Credentials
}

// R2Credentials sign the app's requests to Cloudflare R2.
type R2Credentials struct {
	AccountID, KeyID, Secret string
}

// ParseArgs reads the command-line flags (without the program name) and the
// environment through getenv (os.Getenv in main). Like the flag package, it
// writes errors and usage to output itself.
func ParseArgs(args []string, getenv func(string) string, output io.Writer) (Config, error) {
	var c Config
	flags := flag.NewFlagSet("petshop", flag.ContinueOnError)
	flags.SetOutput(output)
	flags.TextVar(&c.LogLevel, "log-level", slog.LevelInfo, "logging level: debug, info, warn or error")
	flags.IntVar(&c.Port, "port", 8790, "port to listen on at 127.0.0.1")
	flags.StringVar(&c.DBPath, "db", "petshop.sqlite", "path to the SQLite file, created if it does not exist")
	flags.StringVar(&c.RembgPath, "rembg", ".venv/bin/rembg", "path to the rembg command (make dev and make run install it there)")
	flags.StringVar(&c.FFmpegPath, "ffmpeg", "ffmpeg", "path to the ffmpeg command, which removes a video's sound and takes its frames out, or its name on the PATH")
	flags.StringVar(&c.FFprobePath, "ffprobe", "ffprobe", "path to the ffprobe command, which comes with ffmpeg, or its name on the PATH")
	flags.StringVar(&c.R2Bucket, "r2-bucket", "", "Cloudflare R2 bucket that lends step 3's images to Runpod (required unless -fake-runpod)")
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
	// An empty path would make SQLite open a temporary database.
	if c.DBPath == "" {
		return fail(fmt.Errorf("-db must not be empty"))
	}
	if c.RembgPath == "" {
		return fail(fmt.Errorf("-rembg must not be empty"))
	}
	if c.FFmpegPath == "" {
		return fail(fmt.Errorf("-ffmpeg must not be empty"))
	}
	if c.FFprobePath == "" {
		return fail(fmt.Errorf("-ffprobe must not be empty"))
	}
	if c.R2Bucket == "" && c.FakeRunpod == "" {
		return fail(fmt.Errorf("-r2-bucket must be set unless -fake-runpod is; make run passes R2_BUCKET"))
	}
	// The fakes take the place of Runpod and R2, so nothing needs a secret.
	if c.FakeRunpod != "" {
		return c, nil
	}
	c.RunpodAPIKey = getenv("RUNPOD_API_KEY")
	if c.RunpodAPIKey == "" {
		err := errors.New("RUNPOD_API_KEY is not set; set it in the environment before make run, or use make dev, which needs no key")
		fmt.Fprintln(output, err)
		return Config{}, err
	}
	c.R2 = R2Credentials{AccountID: getenv("R2_ACCOUNT_ID"), KeyID: getenv("R2_ACCESS_KEY_ID"), Secret: getenv("R2_SECRET_ACCESS_KEY")}
	if c.R2.AccountID == "" || c.R2.KeyID == "" || c.R2.Secret == "" {
		err := errors.New("R2_ACCOUNT_ID, R2_ACCESS_KEY_ID and R2_SECRET_ACCESS_KEY must be set; set them in the environment before make run, or use make dev, which needs none")
		fmt.Fprintln(output, err)
		return Config{}, err
	}
	return c, nil
}
