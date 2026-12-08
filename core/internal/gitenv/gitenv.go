// Package gitenv keeps inherited GIT_ variables from steering git to another repository or configuration.
package gitenv

import (
	"os"
	"slices"
	"strings"
)

// Environ returns the process environment without any GIT_ variable, whatever its case.
func Environ() []string {
	return slices.DeleteFunc(os.Environ(), isGitVariable)
}

func isGitVariable(entry string) bool {
	name, _, _ := strings.Cut(entry, "=")
	return strings.HasPrefix(strings.ToUpper(name), "GIT_")
}
