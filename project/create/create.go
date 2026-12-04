// Package create serves step 1 before a project exists: the page that
// asks for its name, and the form post that creates the project.
package create

import (
	"net/http"

	"github.com/ryotaro612/petshop/layout"
	"github.com/ryotaro612/petshop/project"
	"github.com/ryotaro612/petshop/project/step"
	"github.com/starfederation/datastar-go/datastar"
)

// NewPageHandler serves step 1 for a project that does not exist yet.
func NewPageHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		layout.Serve(w, r, project.NewPath, "New project", body())
	})
}

// NewSubmitHandler creates a project from step 1's form and moves the
// browser to it; an unacceptable name answers with the form and a message.
func NewSubmitHandler(store project.Store) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Read the form before the response starts.
		value := r.FormValue("name")
		sse := datastar.NewSSE(w, r)
		name, problem := project.Name(value).Validate()
		if problem != "" {
			sse.PatchElementTempl(step.NameForm("/projects", value, problem, false))
			return
		}
		p, err := store.Create(r.Context(), name)
		if err != nil {
			sse.PatchElementTempl(step.NameForm("/projects", name, "Could not create the project.", false))
			return
		}
		path := "/projects/" + p.ProjectID
		sse.PatchElementTempl(layout.Content(p.Name, step.Body(p, false)))
		sse.MarshalAndPatchSignals(map[string]string{"path": path})
		sse.ExecuteScript("history.pushState(null, '', '" + path + "')")
	})
}
