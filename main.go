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

// shutdownDeadline bounds how long work in progress may continue after
// Ctrl-C; make dev's air waits a little longer (kill_delay in .air.toml).
const shutdownDeadline = 30 * time.Second

// videoPollInterval is how often the app asks Runpod about running videos.
const videoPollInterval = 5 * time.Second

// framePollInterval is how often the app looks for videos whose frames step
// 4 asked for.
const framePollInterval = 2 * time.Second

// fakeQueued and fakeRunning are how long a job of the fake Runpod waits in
// its queue and then runs, so the page shows both states.
const (
	fakeQueued  = 5 * time.Second
	fakeRunning = 10 * time.Second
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
	client := runpod.New(c.RunpodAPIKey, httpClient)
	lender, err := videoLender(signaled, c, &client)
	if err != nil {
		slog.Error("video requests", "err", err)
		os.Exit(1)
	}
	// Step 3's videos are collected in the background until the shutdown
	// starts; the next start resumes the jobs still running.
	go studio.NewWorker(db, logger, client, lender, c.FFmpegPath).Run(signaled, videoPollInterval)
	// Step 4's frames are cut out in the background too, one video at a time.
	// Their files are a cache the system may clear: step 4 makes them again.
	frameDir := filepath.Join(os.TempDir(), "petshop-frames")
	go reel.NewExtractor(db, logger, reel.Tools{FFmpeg: c.FFmpegPath, FFprobe: c.FFprobePath}, frameDir).Run(signaled, framePollInterval)
	server := &http.Server{Addr: addr, Handler: app.NewMux(client, lender, db, logger, c.RembgPath, frameDir)}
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
	slog.Info("shutting down", "deadline", shutdownDeadline.String())
	deadline, cancel := context.WithTimeout(context.Background(), shutdownDeadline)
	defer cancel()
	if err := server.Shutdown(deadline); err != nil {
		slog.Warn("requests still running at the deadline end with the app", "err", err)
	}
}

// videoLender returns where step 3 lends images to Runpod: the R2 bucket.
// With -fake-runpod, it starts a fake Runpod and a fake R2 that live until
// ctx is canceled, and points client and the bucket at them, so the app
// sends nothing outside: videos, the balance and the lent images are faked.
func videoLender(ctx context.Context, c app.Config, client *runpod.Client) (studio.Lender, error) {
	if c.FakeRunpod == "" {
		return r2.New(c.R2.AccountID, c.R2.KeyID, c.R2.Secret, c.R2Bucket)
	}
	server, err := fake.Start(ctx, c.FakeRunpod, fakeQueued, fakeRunning)
	if err != nil {
		return nil, err
	}
	client.BaseURL, client.PublicURL = server.URL, server.URL
	bucket, err := fake.StartBucket(ctx)
	if err != nil {
		return nil, err
	}
	slog.Warn("fake Runpod and R2: nothing is sent to Runpod or R2; every video is the same sample, and the balance is made up", "video", c.FakeRunpod)
	return r2.NewAt(bucket.Endpoint, false, "fake", "fake", "petshop")
}
