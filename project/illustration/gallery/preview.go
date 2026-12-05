package gallery

import (
	"context"
	"errors"
	"fmt"

	"github.com/ryotaro612/petshop/project/illustration/retouch"
)

// Previewer makes and keeps the drafts of a project's upload.
type Previewer struct {
	images Store
	editor retouch.Editor
}

// NewPreviewer returns a Previewer that keeps drafts in images and makes
// them with editor.
func NewPreviewer(images Store, editor retouch.Editor) Previewer {
	return Previewer{images: images, editor: editor}
}

// ErrEdit marks a failure of the edits themselves, such as rembg failing.
var ErrEdit = errors.New("edit image")

// Preview returns the project's draft with the edits e, making and storing
// it from the upload when it is new, or ErrNotFound when there is no upload.
// A filled transparent draft starts from the transparent one when it exists,
// so rembg runs at most once per upload.
func (p Previewer) Preview(ctx context.Context, projectID string, e retouch.Edits) (Draft, error) {
	if dr, err := p.images.DraftFor(ctx, projectID, e); !errors.Is(err, ErrNotFound) {
		return dr, err
	}
	u, err := p.images.CurrentUpload(ctx, projectID)
	if err != nil {
		return Draft{}, err
	}
	data, todo := u.Data, e
	if e.Transparent && e.Fill {
		t, err := p.images.DraftFor(ctx, projectID, retouch.Edits{Transparent: true})
		switch {
		case err == nil:
			if data, err = p.images.DraftData(ctx, projectID, t.ID); err != nil {
				return Draft{}, err
			}
			todo = retouch.Edits{Fill: true}
		case !errors.Is(err, ErrNotFound):
			return Draft{}, err
		}
	}
	out, err := p.editor.Apply(ctx, data, todo)
	if err != nil {
		p.images.logged(ctx, "edit image", err)
		return Draft{}, fmt.Errorf("%w: %w", ErrEdit, err)
	}
	if err := p.images.AddDraft(ctx, projectID, e, out); err != nil {
		return Draft{}, err
	}
	return p.images.DraftFor(ctx, projectID, e)
}
