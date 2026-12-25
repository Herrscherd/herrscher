package skills

import "io/fs"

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
