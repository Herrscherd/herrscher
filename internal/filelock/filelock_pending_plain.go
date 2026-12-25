//go:build !unix && !windows

package filelock

func isPendingDeletion(error) bool {
	return false
}
