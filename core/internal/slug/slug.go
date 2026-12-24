// Package slug turns a name a person typed into the name its files and records are kept under.
package slug

import (
	"regexp"
	"strings"
)

const (
	maxLength = 64
	edges     = "-_"
)

var refused = regexp.MustCompile(`[^a-z0-9_-]+`)

// Of returns the lowercase slug of name, made of letters, digits, hyphens and underscores. It is empty when name holds nothing usable.
func Of(name string) string {
	slug := strings.Trim(refused.ReplaceAllString(strings.ToLower(strings.TrimSpace(name)), "-"), edges)
	if len(slug) > maxLength {
		return strings.Trim(slug[:maxLength], edges)
	}
	return slug
}
