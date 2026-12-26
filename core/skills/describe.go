package skills

import (
	"io/fs"

	"github.com/Herrscherd/herrscher/core/contextwindow"
)

// Describe returns the description declared by the frontmatter of the skill at the root of fsys, or an empty string when there is none.
func Describe(fsys fs.FS) string {
	content, err := readBounded(fsys, skillFile)
	if err != nil {
		return ""
	}
	front, state := parseFrontmatter(content)
	if state != frontmatterClosed {
		return ""
	}
	return NormalizeDescription(front.description)
}

// BodyOf returns the markdown body of the skill at the root of fsys, with its frontmatter stripped, as the expansions of a turn carry it.
func BodyOf(fsys fs.FS) (string, error) {
	content, err := readBounded(fsys, skillFile)
	if err != nil {
		return "", err
	}
	return stripFrontmatter(content), nil
}

// BodyTokens estimates what the body of a skill costs when it is opened in a turn.
func BodyTokens(body string) int {
	return contextwindow.EstimateTokens(body)
}
