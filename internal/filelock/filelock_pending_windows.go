//go:build windows

package filelock

import (
	"errors"
	"syscall"
)

func isPendingDeletion(err error) bool {
	return errors.Is(err, syscall.ERROR_ACCESS_DENIED)
}
