package illustration

import (
	"bytes"
	"errors"
	"log/slog"
	"testing"

	"github.com/ryotaro612/petshop/db/dbtest"
	"github.com/ryotaro612/petshop/project"
	"github.com/ryotaro612/petshop/project/illustration/retouch"
)

var (
	cyanKey    = retouch.KeyColor{R: 0, G: 255, B: 255, A: 255}
	magentaKey = retouch.KeyColor{R: 255, G: 0, B: 255, A: 255}
)

// newStore returns a Store on a new database with one project, and that
// project's id.
func newStore(t *testing.T) (Store, string) {
	t.Helper()
	db := dbtest.Open(t)
	logger := slog.New(slog.DiscardHandler)
	p, err := project.NewStore(db, logger).Create(t.Context(), "Alice idle")
	if err != nil {
		t.Fatal(err)
	}
	return NewStore(db, logger), p.ProjectID
}

// anotherProject creates a second project beside s's and returns its id.
func anotherProject(t *testing.T, s Store) string {
	t.Helper()
	p, err := project.NewStore(s.db, slog.New(slog.DiscardHandler)).Create(t.Context(), "Bob walk")
	if err != nil {
		t.Fatal(err)
	}
	return p.ProjectID
}

// savedImage uploads data, keeps it as the unedited draft, saves it, and
// returns the new image's id.
func savedImage(t *testing.T, s Store, projectID string, data []byte) string {
	t.Helper()
	ctx := t.Context()
	if err := s.replaceUpload(ctx, projectID, upload{Name: "alice.png", Data: data}); err != nil {
		t.Fatal(err)
	}
	if err := s.addDraft(ctx, projectID, retouch.Edits{}, retouch.Result{Data: data}); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.save(ctx, projectID, retouch.Edits{}); err != nil || !ok {
		t.Fatalf("save = %v, %v; want true, nil", ok, err)
	}
	g, err := s.list(ctx, projectID)
	if err != nil || len(g.Images) == 0 {
		t.Fatalf("list after save = %v, %v; want an image", g, err)
	}
	return g.Images[0].ImageID
}

func TestStoreListNewestFirst(t *testing.T) {
	t.Parallel()
	sut, projectID := newStore(t)
	older := savedImage(t, sut, projectID, []byte("older"))
	newer := savedImage(t, sut, projectID, []byte("newer"))

	got, err := sut.list(t.Context(), projectID)

	if err != nil {
		t.Fatalf("list = %v, want no error", err)
	}
	if len(got.Images) != 2 || got.Images[0].ImageID != newer || got.Images[1].ImageID != older {
		t.Errorf("list = %v, want [%s %s], newest first", got.Images, newer, older)
	}
	if got.Selected != "" {
		t.Errorf("list.Selected = %q before any choice, want empty", got.Selected)
	}
}

func TestStoreChoose(t *testing.T) {
	t.Parallel()
	sut, projectID := newStore(t)
	id := savedImage(t, sut, projectID, []byte("image"))

	err := sut.choose(t.Context(), projectID, id)

	if err != nil {
		t.Fatalf("choose = %v, want no error", err)
	}
	if g, _ := sut.list(t.Context(), projectID); g.Selected != id {
		t.Errorf("list.Selected after choose(%s) = %q, want %q", id, g.Selected, id)
	}
}

func TestStoreChooseOtherProjectsImage(t *testing.T) {
	t.Parallel()
	sut, projectID := newStore(t)
	id := savedImage(t, sut, projectID, []byte("image"))

	err := sut.choose(t.Context(), anotherProject(t, sut), id)

	if err == nil {
		t.Error("choose with another project's image = nil error, want the foreign key to refuse it")
	}
}

func TestStoreDeleteClearsSelection(t *testing.T) {
	t.Parallel()
	sut, projectID := newStore(t)
	id := savedImage(t, sut, projectID, []byte("image"))
	if err := sut.choose(t.Context(), projectID, id); err != nil {
		t.Fatal(err)
	}

	err := sut.delete(t.Context(), projectID, id)

	if err != nil {
		t.Fatalf("delete = %v, want no error", err)
	}
	if g, _ := sut.list(t.Context(), projectID); g.Selected != "" {
		t.Errorf("list.Selected after deleting the selected image = %q, want empty", g.Selected)
	}
}

func TestStoreNotFound(t *testing.T) {
	t.Parallel()
	sut, projectID := newStore(t)
	ctx := t.Context()
	const missing = "0193a7c0-0000-7000-8000-000000000000"
	tests := []struct {
		name string
		find func() error
	}{
		{name: "data", find: func() error { _, err := sut.data(ctx, missing); return err }},
		{name: "currentUpload", find: func() error { _, err := sut.currentUpload(ctx, projectID); return err }},
		{name: "draftFor", find: func() error { _, err := sut.draftFor(ctx, projectID, retouch.Edits{}); return err }},
		{name: "latestDraft", find: func() error { _, err := sut.latestDraft(ctx, projectID); return err }},
		{name: "draftData", find: func() error { _, err := sut.draftData(ctx, projectID, missing); return err }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.find()

			if !errors.Is(err, errNotFound) {
				t.Errorf("%s on an empty project = %v, want errNotFound", tt.name, err)
			}
		})
	}
}

func TestStoreDraftForMatchesEdits(t *testing.T) {
	t.Parallel()
	sut, projectID := newStore(t)
	ctx := t.Context()
	if err := sut.replaceUpload(ctx, projectID, upload{Name: "alice.png", Data: []byte("upload")}); err != nil {
		t.Fatal(err)
	}
	if err := sut.addDraft(ctx, projectID, retouch.Edits{Transparent: true}, retouch.Result{Data: []byte("cut out")}); err != nil {
		t.Fatal(err)
	}
	if err := sut.addDraft(ctx, projectID, retouch.Edits{Transparent: true, Fill: true}, retouch.Result{Data: []byte("keyed"), Key: cyanKey}); err != nil {
		t.Fatal(err)
	}

	got, err := sut.draftFor(ctx, projectID, retouch.Edits{Transparent: true, Fill: true})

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
	if err := sut.replaceUpload(ctx, projectID, upload{Name: "alice.png", Data: []byte("upload")}); err != nil {
		t.Fatal(err)
	}
	if err := sut.addDraft(ctx, projectID, retouch.Edits{Fill: true}, retouch.Result{Data: []byte("cyan"), Key: cyanKey}); err != nil {
		t.Fatal(err)
	}

	err := sut.addDraft(ctx, projectID, retouch.Edits{Fill: true}, retouch.Result{Data: []byte("magenta"), Key: magentaKey})

	if err == nil {
		t.Error("addDraft with the same edits twice = nil error, want the unique index to refuse it")
	}
}

func TestStoreLatestDraft(t *testing.T) {
	t.Parallel()
	sut, projectID := newStore(t)
	ctx := t.Context()
	if err := sut.replaceUpload(ctx, projectID, upload{Name: "alice.png", Data: []byte("upload")}); err != nil {
		t.Fatal(err)
	}
	if err := sut.addDraft(ctx, projectID, retouch.Edits{}, retouch.Result{Data: []byte("plain")}); err != nil {
		t.Fatal(err)
	}
	if err := sut.addDraft(ctx, projectID, retouch.Edits{Fill: true}, retouch.Result{Data: []byte("keyed"), Key: cyanKey}); err != nil {
		t.Fatal(err)
	}

	got, err := sut.latestDraft(ctx, projectID)

	if err != nil || got.Key != "#00FFFF" {
		t.Errorf("latestDraft = %+v, %v; want the keyed draft, added last", got, err)
	}
}

func TestStoreReplaceUploadDeletesDrafts(t *testing.T) {
	t.Parallel()
	sut, projectID := newStore(t)
	ctx := t.Context()
	if err := sut.replaceUpload(ctx, projectID, upload{Name: "alice.png", Data: []byte("first")}); err != nil {
		t.Fatal(err)
	}
	if err := sut.addDraft(ctx, projectID, retouch.Edits{}, retouch.Result{Data: []byte("first")}); err != nil {
		t.Fatal(err)
	}

	err := sut.replaceUpload(ctx, projectID, upload{Name: "bob.png", Data: []byte("second")})

	if err != nil {
		t.Fatalf("replaceUpload = %v, want no error", err)
	}
	if _, err := sut.latestDraft(ctx, projectID); !errors.Is(err, errNotFound) {
		t.Errorf("latestDraft after a new upload = %v, want errNotFound", err)
	}
	if u, _ := sut.currentUpload(ctx, projectID); u.Name != "bob.png" {
		t.Errorf("currentUpload after a new upload = %q, want bob.png", u.Name)
	}
}

func TestStoreRemoveUploadDeletesDrafts(t *testing.T) {
	t.Parallel()
	sut, projectID := newStore(t)
	ctx := t.Context()
	if err := sut.replaceUpload(ctx, projectID, upload{Name: "alice.png", Data: []byte("upload")}); err != nil {
		t.Fatal(err)
	}
	if err := sut.addDraft(ctx, projectID, retouch.Edits{}, retouch.Result{Data: []byte("upload")}); err != nil {
		t.Fatal(err)
	}

	err := sut.removeUpload(ctx, projectID)

	if err != nil {
		t.Fatalf("removeUpload = %v, want no error", err)
	}
	if _, err := sut.latestDraft(ctx, projectID); !errors.Is(err, errNotFound) {
		t.Errorf("latestDraft after removeUpload = %v, want errNotFound", err)
	}
}

func TestStoreSave(t *testing.T) {
	t.Parallel()
	sut, projectID := newStore(t)
	ctx := t.Context()
	if err := sut.replaceUpload(ctx, projectID, upload{Name: "alice.png", Data: []byte("upload")}); err != nil {
		t.Fatal(err)
	}
	if err := sut.addDraft(ctx, projectID, retouch.Edits{}, retouch.Result{Data: []byte("plain")}); err != nil {
		t.Fatal(err)
	}
	if err := sut.addDraft(ctx, projectID, retouch.Edits{Fill: true}, retouch.Result{Data: []byte("keyed"), Key: cyanKey}); err != nil {
		t.Fatal(err)
	}

	ok, err := sut.save(ctx, projectID, retouch.Edits{Fill: true})

	if err != nil || !ok {
		t.Fatalf("save(fill) = %v, %v; want true, nil", ok, err)
	}
	g, _ := sut.list(ctx, projectID)
	if len(g.Images) != 1 || g.Images[0].Name != "alice.png" {
		t.Fatalf("list after save = %v, want one image named alice.png", g.Images)
	}
	if data, _ := sut.data(ctx, g.Images[0].ImageID); !bytes.Equal(data, []byte("keyed")) {
		t.Errorf("the saved image = %q, want the fill draft's %q", data, "keyed")
	}
	// The upload and all its drafts go, so the same draft is not saved twice.
	if _, err := sut.currentUpload(ctx, projectID); !errors.Is(err, errNotFound) {
		t.Errorf("currentUpload after save = %v, want errNotFound", err)
	}
}

func TestStoreSaveWithoutDraft(t *testing.T) {
	t.Parallel()
	sut, projectID := newStore(t)

	ok, err := sut.save(t.Context(), projectID, retouch.Edits{Transparent: true})

	if err != nil || ok {
		t.Errorf("save with no draft = %v, %v; want false, nil", ok, err)
	}
}
