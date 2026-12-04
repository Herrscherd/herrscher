//go:build !darwin && !windows

package agent

const caseInsensitiveNames = false

func sameTrackedName(listed, name string) bool {
	return listed == name
}
