package gallery

import (
	"errors"
	"testing"

	"github.com/ryotaro612/petshop/project/illustration/retouch"
)

func TestStoreReplaceUploadDeletesDrafts(t *testing.T) {
	t.Parallel()
	sut, projectID := newStore(t)
	ctx := t.Context()
	if err := sut.ReplaceUpload(ctx, projectID, Upload{Name: "alice.png", Data: []byte("first")}); err != nil {
		t.Fatal(err)
	}
	if err := sut.AddDraft(ctx, projectID, retouch.Edits{}, retouch.Result{Data: []byte("first")}); err != nil {
		t.Fatal(err)
	}

	err := sut.ReplaceUpload(ctx, projectID, Upload{Name: "bob.png", Data: []byte("second")})

	if err != nil {
		t.Fatalf("replaceUpload = %v, want no error", err)
	}
	if _, err := sut.LatestDraft(ctx, projectID); !errors.Is(err, ErrNotFound) {
		t.Errorf("latestDraft after a new upload = %v, want ErrNotFound", err)
	}
	if u, _ := sut.CurrentUpload(ctx, projectID); u.Name != "bob.png" {
		t.Errorf("currentUpload after a new upload = %q, want bob.png", u.Name)
	}
}

func TestStoreRemoveUploadDeletesDrafts(t *testing.T) {
	t.Parallel()
	sut, projectID := newStore(t)
	ctx := t.Context()
	if err := sut.ReplaceUpload(ctx, projectID, Upload{Name: "alice.png", Data: []byte("upload")}); err != nil {
		t.Fatal(err)
	}
	if err := sut.AddDraft(ctx, projectID, retouch.Edits{}, retouch.Result{Data: []byte("upload")}); err != nil {
		t.Fatal(err)
	}

	err := sut.RemoveUpload(ctx, projectID)

	if err != nil {
		t.Fatalf("removeUpload = %v, want no error", err)
	}
	if _, err := sut.LatestDraft(ctx, projectID); !errors.Is(err, ErrNotFound) {
		t.Errorf("latestDraft after removeUpload = %v, want ErrNotFound", err)
	}
}
