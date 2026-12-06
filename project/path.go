package project

// The paths of a project's step pages, in one place: the projects page, the
// step indicator and the steps' own packages all link to them, and app.NewMux
// routes them.

// NewPath is the page where step 1 starts a project: the projects page's
// New project button opens it, and package naming serves it.
const NewPath = "/projects/new"

// NamePath is step 1's page for the project with id; package naming serves
// it, and a project's tile opens it.
func NamePath(projectID string) string {
	return "/projects/" + projectID
}

// ImagePath is step 2's page for the project with id; package illustration
// serves it.
func ImagePath(projectID string) string {
	return NamePath(projectID) + "/images"
}

// VideoPath is step 3's page for the project with id; package video serves
// it.
func VideoPath(projectID string) string {
	return NamePath(projectID) + "/videos"
}

// SheetPath is step 4's page for the project with id; package sheet serves
// it.
func SheetPath(projectID string) string {
	return NamePath(projectID) + "/sheet"
}
