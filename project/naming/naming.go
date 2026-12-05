// Package naming serves step 1 of a project, naming it: the page that asks for
// the name of a new project and creates it, and a project's own page, where
// the name can be changed.
package naming

import (
	"net/http"

	"github.com/a-h/templ"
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
			showSaveProblem(sse, createPath, name, "Could not create the project")
			return
		}
		path := project.NamePath(p.ProjectID)
		sse.PatchElementTempl(layout.Content(p.Name, body(p)))
		sse.MarshalAndPatchSignals(map[string]string{"path": path, "nameStatus": ""})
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
			showSaveProblem(sse, action, name, "Could not save the name")
			return
		}
		p.Name = name
		sse.PatchElementTempl(layout.Content(p.Name, body(p)))
		// The inline loading says "Saved" in the button's place, then the button returns.
		sse.MarshalAndPatchSignals(map[string]string{"nameStatus": "finished"})
	})
}

// servePage serves step 1 for p: a new project when it has no ID yet, as
// body decides, or the project's own page.
func servePage(w http.ResponseWriter, r *http.Request, p project.Project) {
	path, title := project.NewPath, "New project"
	if p.ProjectID != "" {
		path, title = project.NamePath(p.ProjectID), p.Name
	}
	layout.Serve(w, r, path, title, body(p))
}

// validName returns the trimmed name from the form's value, or shows the form
// posting to action with the problem on the field and reports false.
func validName(sse *datastar.ServerSentEventGenerator, action, value string) (string, bool) {
	name, problem := project.Name(value).Validate()
	if problem != "" {
		show(sse, nameForm(action, value, problem, ""))
		return "", false
	}
	return name, true
}

// showSaveProblem shows the form posting to action with value and why it
// could not be saved.
func showSaveProblem(sse *datastar.ServerSentEventGenerator, action, value, problem string) {
	show(sse, nameForm(action, value, "", problem))
}

// show patches form in and brings the Save button back. Datastar morphs the
// patched form into the shown one, so its data-signals attribute does not run
// again; the response must set $nameStatus itself.
func show(sse *datastar.ServerSentEventGenerator, form templ.Component) {
	sse.PatchElementTempl(form)
	sse.MarshalAndPatchSignals(map[string]string{"nameStatus": ""})
}

// renamePath is where step 1's form posts a new name for p.
func renamePath(p project.Project) string {
	return project.NamePath(p.ProjectID) + "/name"
}
