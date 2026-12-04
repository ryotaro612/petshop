// Package step serves a project's own page at its steps, starting with step
// 1's name form, which package create also shows before the project exists.
package step

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/ryotaro612/petshop/errorpage"
	"github.com/ryotaro612/petshop/layout"
	"github.com/ryotaro612/petshop/project"
	"github.com/starfederation/datastar-go/datastar"
)

// maxProjectName keeps names short enough to fit on a tile.
const maxProjectName = 100

// ValidateName returns the trimmed name, or a message for the user when it is
// not acceptable.
func ValidateName(value string) (string, string) {
	name := strings.TrimSpace(value)
	switch {
	case name == "":
		return "", "Enter a name."
	case utf8.RuneCountInString(name) > maxProjectName:
		return "", "Use at most 100 characters."
	}
	return name, ""
}

// loadProject reads the project named by the {id} path value; ok is false
// when the id is malformed or unknown, or the store failed.
func loadProject(store project.Store, r *http.Request) (project.Project, bool) {
	p, err := store.Get(r.Context(), r.PathValue("id"))
	return p, err == nil
}

// NewPageHandler serves a project at its furthest step; step 1 is the
// only step so far.
func NewPageHandler(store project.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := loadProject(store, r)
		if !ok {
			errorpage.Serve(w, r, http.StatusNotFound)
			return
		}
		layout.Serve(w, r, "/projects/"+p.ProjectID, p.Name, Body(p, false))
	})
}

// NewRenameHandler saves a new name from step 1's form.
func NewRenameHandler(store project.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		value := r.FormValue("name")
		p, ok := loadProject(store, r)
		if !ok {
			errorpage.Serve(w, r, http.StatusNotFound)
			return
		}
		sse := datastar.NewSSE(w, r)
		action := "/projects/" + p.ProjectID + "/name"
		name, problem := ValidateName(value)
		if problem != "" {
			sse.PatchElementTempl(NameForm(action, value, problem, false))
			return
		}
		if err := store.Rename(r.Context(), p.ProjectID, name); err != nil {
			sse.PatchElementTempl(NameForm(action, name, "Could not save the name.", false))
			return
		}
		p.Name = name
		sse.PatchElementTempl(layout.Content(p.Name, Body(p, true)))
	})
}
