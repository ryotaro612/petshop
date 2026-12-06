// Package videotest fakes what step 3 needs outside the app, Runpod and R2,
// for the tests of several packages.
package videotest

import (
	"context"
	"sync"
	"time"
)

// Lender is a fake studio.Lender: it keeps what it is given and returns a URL
// under base instead of uploading to R2.
type Lender struct {
	base string
	// lent is shared by pointer, so copies of the Lender record into one map.
	mu   *sync.Mutex
	lent map[string][]byte
}

// NewLender returns a Lender whose URLs start with base.
func NewLender(base string) Lender {
	return Lender{base: base, mu: new(sync.Mutex), lent: map[string][]byte{}}
}

// Lend keeps data under key and returns base followed by key.
func (l Lender) Lend(_ context.Context, key, _ string, data []byte, _ time.Duration) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lent[key] = data
	return l.base + "/" + key, nil
}

// Remove forgets the data lent under key.
func (l Lender) Remove(_ context.Context, key string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.lent, key)
	return nil
}

// Lent returns the data lent under key, and false if nothing is lent there
// now.
func (l Lender) Lent(key string) ([]byte, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	data, ok := l.lent[key]
	return data, ok
}
