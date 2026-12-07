package manager

import (
	"path/filepath"
	"regexp"
	"strings"
)

var sessionNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

var slugInvalidRe = regexp.MustCompile(`[^a-z0-9_-]+`)

const maxSlugLen = 64

// SessionSlug is the name a session is filed under once created from name.
func SessionSlug(name string) string {
	return slugify(name)
}

func slugify(name string) string {
	slug := slugInvalidRe.ReplaceAllString(strings.ToLower(strings.TrimSpace(name)), "-")
	slug = strings.Trim(slug, "-_")
	if len(slug) > maxSlugLen {
		slug = strings.Trim(slug[:maxSlugLen], "-_")
	}
	return slug
}

var projectRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)

// ValidProject reports whether name is a project directory name the workspace accepts.
func ValidProject(name string) bool {
	return projectRe.MatchString(name)
}

// RepoFor returns the repository directory of project under workspace, or workspace itself when either is empty.
func RepoFor(workspace, project string) string {
	if workspace == "" || project == "" {
		return workspace
	}
	return filepath.Join(workspace, project)
}
