//go:build unix

package filelock

func isPendingDeletion(error) bool {
	return false
}
