//go:build !unix && !windows

package filelock

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func TestTryLockFailsClosedWhereNoFileLockExists(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".lock")
	file, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer closeFile(file)
	locked, lockErr := TryLock(file)
	if locked || !errors.Is(lockErr, ErrUnsupportedPlatform) {
		t.Fatalf("TryLock = %v, %v; want false, ErrUnsupportedPlatform", locked, lockErr)
	}
	if _, err := Acquire(context.Background(), path); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("Acquire = %v; want ErrUnsupportedPlatform", err)
	}
}
