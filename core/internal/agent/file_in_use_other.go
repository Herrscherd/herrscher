//go:build !windows

package agent

func lockedByOpenFile(error) bool {
	return false
}
