// Package r2 puts files in a private Cloudflare R2 bucket and lends them out
// through time-limited presigned URLs, so Runpod can download an image from
// an app that listens only on 127.0.0.1 (S3.5).
package r2

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// Bucket is one R2 bucket, reached through R2's S3-compatible API.
type Bucket struct {
	// client is shared by pointer, as minio-go requires, so every call uses
	// one connection pool.
	client *minio.Client
	name   string
}

// New returns the bucket name of the account accountID, signed in with an
// API token's access key id and secret.
func New(accountID, keyID, secret, name string) (Bucket, error) {
	return NewAt(accountID+".r2.cloudflarestorage.com", true, keyID, secret, name)
}

// NewAt returns the bucket name on the S3-compatible server at endpoint, a
// host and port, over HTTPS when secure is true; the app's fake R2 is
// reached this way.
func NewAt(endpoint string, secure bool, keyID, secret, name string) (Bucket, error) {
	client, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(keyID, secret, ""),
		Secure: secure,
		Region: "auto",
	})
	if err != nil {
		return Bucket{}, fmt.Errorf("r2: %w", err)
	}
	return Bucket{client: client, name: name}, nil
}

// Lend stores data under key and returns a URL that downloads it until ttl
// has passed.
func (b Bucket) Lend(ctx context.Context, key, contentType string, data []byte, ttl time.Duration) (string, error) {
	_, err := b.client.PutObject(ctx, b.name, key, bytes.NewReader(data), int64(len(data)),
		minio.PutObjectOptions{ContentType: contentType})
	if err != nil {
		return "", fmt.Errorf("r2 put %s: %w", key, err)
	}
	u, err := b.client.PresignedGetObject(ctx, b.name, key, ttl, url.Values{})
	if err != nil {
		return "", fmt.Errorf("r2 presign %s: %w", key, err)
	}
	return u.String(), nil
}

// Remove deletes the file under key; a key that does not exist is not an
// error, so a removal can be retried.
func (b Bucket) Remove(ctx context.Context, key string) error {
	if err := b.client.RemoveObject(ctx, b.name, key, minio.RemoveObjectOptions{}); err != nil {
		return fmt.Errorf("r2 remove %s: %w", key, err)
	}
	return nil
}
