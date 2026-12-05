//go:build darwin || windows

package agent

import "strings"

const caseInsensitiveNames = true

func sameTrackedName(listed, name string) bool {
	return strings.EqualFold(listed, name)
}
