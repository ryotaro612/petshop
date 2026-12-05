package gallery

import (
	"errors"
	"log/slog"
	"testing"

	"github.com/ryotaro612/petshop/db/dbtest"
	"github.com/ryotaro612/petshop/project"
	"github.com/ryotaro612/petshop/project/illustration/retouch"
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
	if err := s.ReplaceUpload(ctx, projectID, Upload{Name: "alice.png", Data: data}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddDraft(ctx, projectID, retouch.Edits{}, retouch.Result{Data: data}); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.Save(ctx, projectID, retouch.Edits{}); err != nil || !ok {
		t.Fatalf("save = %v, %v; want true, nil", ok, err)
	}
	g, err := s.Saved(ctx, projectID)
	if err != nil || len(g.Images) == 0 {
		t.Fatalf("list after save = %v, %v; want an image", g, err)
	}
	return g.Images[0].ImageID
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
		{name: "data", find: func() error { _, err := sut.Data(ctx, missing); return err }},
		{name: "currentUpload", find: func() error { _, err := sut.CurrentUpload(ctx, projectID); return err }},
		{name: "draftFor", find: func() error { _, err := sut.DraftFor(ctx, projectID, retouch.Edits{}); return err }},
		{name: "latestDraft", find: func() error { _, err := sut.LatestDraft(ctx, projectID); return err }},
		{name: "draftData", find: func() error { _, err := sut.DraftData(ctx, projectID, missing); return err }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.find()

			if !errors.Is(err, ErrNotFound) {
				t.Errorf("%s on an empty project = %v, want ErrNotFound", tt.name, err)
			}
		})
	}
}
