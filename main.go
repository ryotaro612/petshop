package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/ryotaro612/petshop/app"
	"github.com/ryotaro612/petshop/db"
	"github.com/ryotaro612/petshop/project/sheet/reel"
	"github.com/ryotaro612/petshop/project/video/studio"
	"github.com/ryotaro612/petshop/r2"
	"github.com/ryotaro612/petshop/runpod"
	"github.com/ryotaro612/petshop/runpod/fake"
)

func main() {
	c, err := app.ParseArgs(os.Args[1:], os.Getenv, os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		os.Exit(0)
	}
	if err != nil {
		os.Exit(2)
	}
	logger := app.NewLogger(os.Stderr, c.LogLevel)
	slog.SetDefault(logger)

	db, err := db.Open(c.DBPath)
	if err != nil {
		slog.Error("database", "err", err)
		os.Exit(1)
	}
	defer db.Close()

	// Ctrl-C or SIGTERM starts the shutdown.
	signaled, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()
	addr := fmt.Sprintf("127.0.0.1:%d", c.Port)
	// One HTTP client for every outgoing call, so they share a connection pool.
	httpClient := &http.Client{Timeout: 15 * time.Second}
	remote, err := newServices(signaled, c, httpClient)
	if err != nil {
		slog.Error("video requests", "err", err)
		os.Exit(1)
	}
	// Step 3's videos are collected in the background until the shutdown
	// starts; the next start resumes the jobs still running.
	go studio.NewWorker(db, logger, remote.runpod, remote.uploader, c.FFmpegPath).Run(signaled, c.VideoPollInterval)
	// Step 4's frames are cut out in the background too, one video at a time.
	// Their files are a cache the system may clear: step 4 makes them again.
	frameDir := filepath.Join(os.TempDir(), "petshop-frames")
	go reel.NewExtractor(db, logger, reel.Tools{FFmpeg: c.FFmpegPath, FFprobe: c.FFprobePath}, frameDir).Run(signaled, c.FramePollInterval)
	server := &http.Server{Addr: addr, Handler: app.NewMux(remote.runpod, remote.uploader, db, logger, c.RembgPath, frameDir)}
	served := make(chan error, 1)
	go func() { served <- server.ListenAndServe() }()
	slog.Info("listening", "url", "http://"+addr)
	select {
	case err := <-served:
		slog.Error("server stopped", "err", err)
		os.Exit(1)
	case <-signaled.Done():
	}
	// A second Ctrl-C now stops the app at once.
	stopSignals()

	// Stop accepting connections, and let requests in progress finish until
	// the deadline; whatever still runs then ends when the app exits.
	slog.Info("shutting down", "deadline", c.ShutdownDeadline.String())
	deadline, cancel := context.WithTimeout(context.Background(), c.ShutdownDeadline)
	defer cancel()
	if err := server.Shutdown(deadline); err != nil {
		slog.Warn("requests still running at the deadline end with the app", "err", err)
	}
}

// services are what the app reaches outside itself.
type services struct {
	// runpod generates step 3's videos and reports the balance.
	runpod runpod.Client
	// uploader is where step 3 uploads images for Runpod: the R2 bucket.
	uploader studio.Uploader
}

// How long a job of the fake Runpod waits in its queue and then runs, so the
// page shows both states.
const (
	fakeQueued  = 5 * time.Second
	fakeRunning = 10 * time.Second
)

// newServices returns the real Runpod and R2, which share httpClient. With
// -fake-video, or when something they need is missing, it starts a fake
// Runpod and a fake R2 that live until ctx is canceled and returns those, so
// the app sends nothing outside: videos, the balance and the uploaded images
// are faked.
func newServices(ctx context.Context, c app.Config, httpClient *http.Client) (services, error) {
	client := runpod.New(c.RunpodAPIKey, httpClient)
	if c.FakeVideo == "" {
		bucket, err := r2.New(c.R2)
		return services{runpod: client, uploader: bucket}, err
	}
	server, err := fake.Start(ctx, c.FakeVideo, fakeQueued, fakeRunning)
	if err != nil {
		return services{}, err
	}
	client.BaseURL, client.PublicURL = server.URL, server.URL
	fakeBucket, err := fake.StartBucket(ctx)
	if err != nil {
		return services{}, err
	}
	slog.Warn("fake Runpod and R2: nothing is sent to Runpod or R2; every video is the same sample, and the balance is made up", "video", c.FakeVideo)
	bucket, err := r2.NewAt(fakeBucket.Endpoint, false, "fake", "fake", "petshop")
	return services{runpod: client, uploader: bucket}, err
}
