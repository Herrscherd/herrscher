//go:build !unix && !windows

package filelock

import (
	"context"
	"errors"
	"testing"
)

func TestTryLockFailsClosedWhereNoFileLockExists(t *testing.T) {
	_, root := lockDirRoot(t)
	file, err := OpenIn(root, ".lock")
	if err != nil {
		t.Fatalf("OpenIn: %v", err)
	}
	defer closeFile(file)
	locked, lockErr := TryLock(file)
	if locked || !errors.Is(lockErr, ErrUnsupportedPlatform) {
		t.Fatalf("TryLock = %v, %v; want false, ErrUnsupportedPlatform", locked, lockErr)
	}
	if _, err := AcquireIn(context.Background(), root, ".lock"); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("AcquireIn = %v; want ErrUnsupportedPlatform", err)
	}
}
