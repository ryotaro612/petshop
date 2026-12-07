// Package videotest fakes what step 3 needs outside the app, Runpod and R2,
// for the tests of several packages.
package videotest

import (
	"context"
	"sync"
	"time"
)

// Uploader is a fake studio.Uploader: it keeps what it is given and returns a URL
// under base instead of uploading to R2.
type Uploader struct {
	base string
	// uploaded is shared by pointer, so copies of the Uploader record into one map.
	mu       *sync.Mutex
	uploaded map[string][]byte
}

// NewUploader returns an Uploader whose URLs start with base.
func NewUploader(base string) Uploader {
	return Uploader{base: base, mu: new(sync.Mutex), uploaded: map[string][]byte{}}
}

// Upload keeps data under key and returns base followed by key.
func (u Uploader) Upload(_ context.Context, key, _ string, data []byte, _ time.Duration) (string, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.uploaded[key] = data
	return u.base + "/" + key, nil
}

// Remove forgets the data uploaded under key.
func (u Uploader) Remove(_ context.Context, key string) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	delete(u.uploaded, key)
	return nil
}

// Uploaded returns the data uploaded under key, and false if nothing is uploaded there
// now.
func (u Uploader) Uploaded(key string) ([]byte, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	data, ok := u.uploaded[key]
	return data, ok
}
