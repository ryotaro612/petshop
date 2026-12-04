// Package naming serves step 1 of a project, naming it: the page that asks for
// the name of a new project and creates it, and a project's own page, where
// the name can be changed.
package naming

import (
	"net/http"

	"github.com/ryotaro612/petshop/layout"
	"github.com/ryotaro612/petshop/project"
	"github.com/starfederation/datastar-go/datastar"
)

// createPath is where step 1's form posts a new project's name.
const createPath = "/projects"

// NewStartPageHandler serves step 1 for a project that does not exist yet.
func NewStartPageHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		layout.Serve(w, r, project.NewPath, "New project", body(project.Project{}, false))
	})
}

// NewCreateHandler creates a project from step 1's form and moves the
// browser to it; an unacceptable name answers with the form and a message.
func NewCreateHandler(store project.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Read the form before the response starts.
		value := r.FormValue("name")
		sse := datastar.NewSSE(w, r)
		name, problem := project.Name(value).Validate()
		if problem != "" {
			sse.PatchElementTempl(nameForm(createPath, value, problem, false))
			return
		}
		p, err := store.Create(r.Context(), name)
		if err != nil {
			sse.PatchElementTempl(nameForm(createPath, name, "Could not create the project.", false))
			return
		}
		path := "/projects/" + p.ProjectID
		sse.PatchElementTempl(layout.Content(p.Name, body(p, false)))
		sse.MarshalAndPatchSignals(map[string]string{"path": path})
		sse.ExecuteScript("history.pushState(null, '', '" + path + "')")
	})
}

// NewPageHandler serves a project at its furthest step; step 1 is the
// only step so far.
func NewPageHandler(store project.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := project.Load(w, r, store)
		if !ok {
			return
		}
		layout.Serve(w, r, "/projects/"+p.ProjectID, p.Name, body(p, false))
	})
}

// NewRenameHandler saves a new name from step 1's form.
func NewRenameHandler(store project.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		value := r.FormValue("name")
		p, ok := project.Load(w, r, store)
		if !ok {
			return
		}
		sse := datastar.NewSSE(w, r)
		action := renamePath(p)
		name, problem := project.Name(value).Validate()
		if problem != "" {
			sse.PatchElementTempl(nameForm(action, value, problem, false))
			return
		}
		if err := store.Rename(r.Context(), p.ProjectID, name); err != nil {
			sse.PatchElementTempl(nameForm(action, name, "Could not save the name.", false))
			return
		}
		p.Name = name
		sse.PatchElementTempl(layout.Content(p.Name, body(p, true)))
	})
}

// renamePath is where step 1's form posts a new name for p.
func renamePath(p project.Project) string {
	return "/projects/" + p.ProjectID + "/name"
}
