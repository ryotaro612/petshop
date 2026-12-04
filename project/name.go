package project

import (
	"strings"
	"unicode/utf8"
)

// Name is a project name as the user typed it in step 1's form.
type Name string

// maxNameLength keeps names short enough to fit on a tile.
const maxNameLength = 100

// Validate returns the trimmed name, or a message for the user when it is
// not acceptable.
func (n Name) Validate() (name, problem string) {
	name = strings.TrimSpace(string(n))
	switch {
	case name == "":
		return "", "Enter a name."
	case utf8.RuneCountInString(name) > maxNameLength:
		return "", "Use at most 100 characters."
	}
	return name, ""
}
