// Package gitenv keeps inherited environment variables from steering git to another repository.
package gitenv

import (
	"os"
	"slices"
	"strings"
)

// Environ returns the process environment without the variables that make git read another repository.
func Environ() []string {
	environment := os.Environ()
	return slices.DeleteFunc(environment, redirectsRepository)
}

func redirectsRepository(entry string) bool {
	name, _, _ := strings.Cut(entry, "=")
	return slices.ContainsFunc(redirectingVariables(), func(variable string) bool {
		return strings.EqualFold(variable, name)
	})
}

func redirectingVariables() []string {
	return []string{
		"GIT_ALTERNATE_OBJECT_DIRECTORIES",
		"GIT_COMMON_DIR",
		"GIT_DIR",
		"GIT_INDEX_FILE",
		"GIT_OBJECT_DIRECTORY",
		"GIT_WORK_TREE",
	}
}
