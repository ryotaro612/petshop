package gallery

import (
	"testing"
)

func TestStoreListNewestFirst(t *testing.T) {
	t.Parallel()
	sut, projectID := newStore(t)
	older := savedImage(t, sut, projectID, []byte("older"))
	newer := savedImage(t, sut, projectID, []byte("newer"))

	got, err := sut.Saved(t.Context(), projectID)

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

	err := sut.Choose(t.Context(), projectID, id)

	if err != nil {
		t.Fatalf("choose = %v, want no error", err)
	}
	if g, _ := sut.Saved(t.Context(), projectID); g.Selected != id {
		t.Errorf("list.Selected after choose(%s) = %q, want %q", id, g.Selected, id)
	}
}

func TestStoreChooseOtherProjectsImage(t *testing.T) {
	t.Parallel()
	sut, projectID := newStore(t)
	id := savedImage(t, sut, projectID, []byte("image"))

	err := sut.Choose(t.Context(), anotherProject(t, sut), id)

	if err == nil {
		t.Error("choose with another project's image = nil error, want the foreign key to refuse it")
	}
}

func TestStoreDeleteClearsSelection(t *testing.T) {
	t.Parallel()
	sut, projectID := newStore(t)
	id := savedImage(t, sut, projectID, []byte("image"))
	if err := sut.Choose(t.Context(), projectID, id); err != nil {
		t.Fatal(err)
	}

	err := sut.Delete(t.Context(), projectID, id)

	if err != nil {
		t.Fatalf("delete = %v, want no error", err)
	}
	if g, _ := sut.Saved(t.Context(), projectID); g.Selected != "" {
		t.Errorf("list.Selected after deleting the selected image = %q, want empty", g.Selected)
	}
}
