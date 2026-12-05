package illustration

import "github.com/ryotaro612/petshop/project/illustration/retouch"

// draft is one combination of edits applied to the project's upload, shown
// for checking before it is saved; only the saved result is kept (S2.6).
type draft struct {
	ID string `db:"image_draft_id"`
	// Name is the upload's file name.
	Name        string `db:"name"`
	Transparent bool   `db:"transparent"`
	// Key is the fill's "#RRGGBB", empty when the draft was not filled.
	Key string `db:"key_color"`
}

// edits are the edits that made the draft.
func (d draft) edits() retouch.Edits {
	return retouch.Edits{Transparent: d.Transparent, Fill: d.Key != ""}
}
