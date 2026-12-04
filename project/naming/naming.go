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
		servePage(w, r, project.Project{})
	})
}

// NewCreateHandler creates a project from step 1's form and moves the
// browser to it; an unacceptable name answers with the form and a message.
func NewCreateHandler(store project.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Read the form before the response starts.
		value := r.FormValue("name")
		sse := datastar.NewSSE(w, r)
		name, ok := validName(sse, createPath, value)
		if !ok {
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
		servePage(w, r, p)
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
		name, ok := validName(sse, action, value)
		if !ok {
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

// servePage serves step 1 for p: a new project when it has no ID yet, as
// body decides, or the project's own page.
func servePage(w http.ResponseWriter, r *http.Request, p project.Project) {
	path, title := project.NewPath, "New project"
	if p.ProjectID != "" {
		path, title = "/projects/"+p.ProjectID, p.Name
	}
	layout.Serve(w, r, path, title, body(p, false))
}

// validName returns the trimmed name from the form's value, or shows the form
// posting to action with the problem and reports false.
func validName(sse *datastar.ServerSentEventGenerator, action, value string) (string, bool) {
	name, problem := project.Name(value).Validate()
	if problem != "" {
		sse.PatchElementTempl(nameForm(action, value, problem, false))
		return "", false
	}
	return name, true
}

// renamePath is where step 1's form posts a new name for p.
func renamePath(p project.Project) string {
	return "/projects/" + p.ProjectID + "/name"
}
