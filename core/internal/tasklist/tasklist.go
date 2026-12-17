// Package tasklist counts the task boxes of a markdown issue body.
package tasklist

import (
	"regexp"
	"strings"
)

// Tally is the number of task boxes a body holds and how many of them are ticked.
type Tally struct {
	Checked int
	Total   int
}

var taskBox = regexp.MustCompile(`^[ \t]*[-*+][ \t]+\[([ xX])\](?:[ \t]|$)`)

// Count returns the task boxes of a markdown body, ignoring the lines inside a fenced code block.
func Count(body string) Tally {
	var tally Tally
	var fence string
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSuffix(line, "\r")
		trimmed := strings.TrimLeft(line, " \t")
		if fence != "" {
			if closesFence(trimmed, fence) {
				fence = ""
			}
			continue
		}
		if marker := opensFence(trimmed); marker != "" {
			fence = marker
			continue
		}
		match := taskBox.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		tally.Total++
		if match[1] != " " {
			tally.Checked++
		}
	}
	return tally
}

func opensFence(trimmed string) string {
	for _, marker := range []string{"```", "~~~"} {
		if strings.HasPrefix(trimmed, marker) {
			return marker
		}
	}
	return ""
}

func closesFence(trimmed, marker string) bool {
	fence := strings.TrimRight(trimmed, " \t")
	return len(fence) >= len(marker) && strings.Trim(fence, marker[:1]) == ""
}
