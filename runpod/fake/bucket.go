package fake

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

// Bucket is a fake of Cloudflare R2 on 127.0.0.1: enough of the S3 protocol
// for r2.Bucket to put a file, read it through a presigned URL, and remove
// it. It checks no signature, and keeps the files in memory.
type Bucket struct {
	// Endpoint is its host and port, for r2.NewAt.
	Endpoint string
	// files is shared by pointer with the handler goroutines.
	mu    *sync.Mutex
	files map[string][]byte
}

// StartBucket serves a fake bucket until ctx is canceled.
func StartBucket(ctx context.Context) (Bucket, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return Bucket{}, err
	}
	b := Bucket{Endpoint: ln.Addr().String(), mu: new(sync.Mutex), files: map[string][]byte{}}
	server := &http.Server{Handler: http.HandlerFunc(b.serve)}
	go server.Serve(ln)
	go func() {
		<-ctx.Done()
		server.Close()
	}()
	return b, nil
}

// serve answers S3's object requests; the path, /bucket/key, names the file.
func (b Bucket) serve(w http.ResponseWriter, r *http.Request) {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch r.Method {
	case http.MethodPut:
		data, err := body(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		b.files[r.URL.Path] = data
		w.Header().Set("ETag", `"fake"`)
	case http.MethodGet, http.MethodHead:
		data, ok := b.files[r.URL.Path]
		if !ok {
			http.Error(w, "NoSuchKey", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", http.DetectContentType(data))
		w.Write(data)
	case http.MethodDelete:
		delete(b.files, r.URL.Path)
		w.WriteHeader(http.StatusNoContent)
	default:
		http.Error(w, "not implemented by the fake bucket", http.StatusNotImplemented)
	}
}

// body returns an upload's bytes. Over plain HTTP, S3 clients sign uploads
// in chunks ("aws-chunked"): each chunk is its size in hex and a signature
// on one line, then its bytes; a chunk of size 0 ends the file.
func body(r *http.Request) ([]byte, error) {
	if !strings.HasPrefix(r.Header.Get("X-Amz-Content-Sha256"), "STREAMING-") {
		return io.ReadAll(r.Body)
	}
	in := bufio.NewReader(r.Body)
	var data []byte
	for {
		line, err := in.ReadString('\n')
		if err != nil {
			return nil, err
		}
		size, err := strconv.ParseInt(strings.SplitN(strings.TrimSpace(line), ";", 2)[0], 16, 64)
		if err != nil {
			return nil, err
		}
		if size == 0 {
			return data, nil
		}
		chunk := make([]byte, size)
		if _, err := io.ReadFull(in, chunk); err != nil {
			return nil, err
		}
		data = append(data, chunk...)
		// The line break after the chunk's bytes.
		if _, err := in.ReadString('\n'); err != nil {
			return nil, err
		}
	}
}
