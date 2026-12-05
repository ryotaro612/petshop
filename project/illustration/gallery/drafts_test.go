package gallery

import (
	"bytes"
	"errors"
	"testing"

	"github.com/ryotaro612/petshop/project/illustration/retouch"
)

// cyanKey and magentaKey are fill colors a draft can have.
var (
	cyanKey    = retouch.KeyColor{R: 0, G: 255, B: 255, A: 255}
	magentaKey = retouch.KeyColor{R: 255, G: 0, B: 255, A: 255}
)

func TestStoreDraftForMatchesEdits(t *testing.T) {
	t.Parallel()
	sut, projectID := newStore(t)
	ctx := t.Context()
	if err := sut.ReplaceUpload(ctx, projectID, Upload{Name: "alice.png", Data: []byte("upload")}); err != nil {
		t.Fatal(err)
	}
	if err := sut.AddDraft(ctx, projectID, retouch.Edits{Transparent: true}, retouch.Result{Data: []byte("cut out")}); err != nil {
		t.Fatal(err)
	}
	if err := sut.AddDraft(ctx, projectID, retouch.Edits{Transparent: true, Fill: true}, retouch.Result{Data: []byte("keyed"), Key: cyanKey}); err != nil {
		t.Fatal(err)
	}

	got, err := sut.DraftFor(ctx, projectID, retouch.Edits{Transparent: true, Fill: true})

	if err != nil {
		t.Fatalf("draftFor(transparent, fill) = %v, want no error", err)
	}
	if !got.Transparent || got.Key != "#00FFFF" || got.Name != "alice.png" {
		t.Errorf("draftFor(transparent, fill) = %+v, want the transparent draft keyed #00FFFF, named alice.png", got)
	}
}

func TestStoreOneDraftPerEdits(t *testing.T) {
	t.Parallel()
	sut, projectID := newStore(t)
	ctx := t.Context()
	if err := sut.ReplaceUpload(ctx, projectID, Upload{Name: "alice.png", Data: []byte("upload")}); err != nil {
		t.Fatal(err)
	}
	if err := sut.AddDraft(ctx, projectID, retouch.Edits{Fill: true}, retouch.Result{Data: []byte("cyan"), Key: cyanKey}); err != nil {
		t.Fatal(err)
	}

	err := sut.AddDraft(ctx, projectID, retouch.Edits{Fill: true}, retouch.Result{Data: []byte("magenta"), Key: magentaKey})

	if err == nil {
		t.Error("addDraft with the same edits twice = nil error, want the unique index to refuse it")
	}
}

func TestStoreLatestDraft(t *testing.T) {
	t.Parallel()
	sut, projectID := newStore(t)
	ctx := t.Context()
	if err := sut.ReplaceUpload(ctx, projectID, Upload{Name: "alice.png", Data: []byte("upload")}); err != nil {
		t.Fatal(err)
	}
	if err := sut.AddDraft(ctx, projectID, retouch.Edits{}, retouch.Result{Data: []byte("plain")}); err != nil {
		t.Fatal(err)
	}
	if err := sut.AddDraft(ctx, projectID, retouch.Edits{Fill: true}, retouch.Result{Data: []byte("keyed"), Key: cyanKey}); err != nil {
		t.Fatal(err)
	}

	got, err := sut.LatestDraft(ctx, projectID)

	if err != nil || got.Key != "#00FFFF" {
		t.Errorf("latestDraft = %+v, %v; want the keyed draft, added last", got, err)
	}
}

func TestStoreSave(t *testing.T) {
	t.Parallel()
	sut, projectID := newStore(t)
	ctx := t.Context()
	if err := sut.ReplaceUpload(ctx, projectID, Upload{Name: "alice.png", Data: []byte("upload")}); err != nil {
		t.Fatal(err)
	}
	if err := sut.AddDraft(ctx, projectID, retouch.Edits{}, retouch.Result{Data: []byte("plain")}); err != nil {
		t.Fatal(err)
	}
	if err := sut.AddDraft(ctx, projectID, retouch.Edits{Fill: true}, retouch.Result{Data: []byte("keyed"), Key: cyanKey}); err != nil {
		t.Fatal(err)
	}

	ok, err := sut.Save(ctx, projectID, retouch.Edits{Fill: true})

	if err != nil || !ok {
		t.Fatalf("save(fill) = %v, %v; want true, nil", ok, err)
	}
	g, _ := sut.Saved(ctx, projectID)
	if len(g.Images) != 1 || g.Images[0].Name != "alice.png" {
		t.Fatalf("list after save = %v, want one image named alice.png", g.Images)
	}
	if data, _ := sut.Data(ctx, g.Images[0].ImageID); !bytes.Equal(data, []byte("keyed")) {
		t.Errorf("the saved image = %q, want the fill draft's %q", data, "keyed")
	}
	// The upload and all its drafts go, so the same draft is not saved twice.
	if _, err := sut.CurrentUpload(ctx, projectID); !errors.Is(err, ErrNotFound) {
		t.Errorf("currentUpload after save = %v, want ErrNotFound", err)
	}
}

func TestStoreSaveWithoutDraft(t *testing.T) {
	t.Parallel()
	sut, projectID := newStore(t)

	ok, err := sut.Save(t.Context(), projectID, retouch.Edits{Transparent: true})

	if err != nil || ok {
		t.Errorf("save with no draft = %v, %v; want false, nil", ok, err)
	}
}
