package skilllibrary

import "strings"

const (
	frontmatterFence = "---"
	maxHeadingLevel  = 6
)

func markdownSections(lines []string) []string {
	titles := make([]string, len(lines))
	current, fence := "", ""
	for index := frontmatterEnd(lines); index < len(lines); index++ {
		trimmed := strings.TrimLeft(lines[index], " ")
		switch {
		case fence == "" && strings.HasPrefix(trimmed, "```"):
			fence = "```"
		case fence == "" && strings.HasPrefix(trimmed, "~~~"):
			fence = "~~~"
		case fence != "" && strings.HasPrefix(trimmed, fence):
			fence = ""
		case fence == "":
			if title, heading := headingTitle(trimmed); heading {
				current = title
			}
		}
		titles[index] = current
	}
	return titles
}

func frontmatterEnd(lines []string) int {
	if len(lines) == 0 || strings.TrimRight(lines[0], " \t\r") != frontmatterFence {
		return 0
	}
	for index := 1; index < len(lines); index++ {
		if strings.TrimRight(lines[index], " \t\r") == frontmatterFence {
			return index + 1
		}
	}
	return 0
}

func headingTitle(trimmed string) (string, bool) {
	level := len(trimmed) - len(strings.TrimLeft(trimmed, "#"))
	if level < 1 || level > maxHeadingLevel {
		return "", false
	}
	rest := trimmed[level:]
	if rest != "" && rest[0] != ' ' && rest[0] != '\t' {
		return "", false
	}
	return strings.TrimSpace(strings.TrimRight(strings.TrimSpace(rest), "#")), true
}
