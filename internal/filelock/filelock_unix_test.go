//go:build unix

package filelock

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenInRefusesASymbolicLink(t *testing.T) {
	dir, root := lockDirRoot(t)
	target := filepath.Join(dir, "target")
	if err := os.WriteFile(target, nil, 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	link := filepath.Join(dir, ".lock")
	if err := os.Symlink(target, link); err != nil {
		t.Fatalf("Symlink: %v", err)
	}
	file, err := OpenIn(root, ".lock")
	if !errors.Is(err, ErrSymlink) {
		if file != nil {
			closeFile(file)
		}
		t.Fatalf("OpenIn of a symbolic link = %v, want ErrSymlink", err)
	}
}

func TestCheckOwnerRefusesAFileOfAnotherUser(t *testing.T) {
	_, root := lockDirRoot(t)
	file, err := OpenIn(root, ".lock")
	if err != nil {
		t.Fatalf("OpenIn: %v", err)
	}
	defer closeFile(file)
	if err := checkOwner(file, os.Getuid()); err != nil {
		t.Fatalf("checkOwner for the owner = %v, want nil", err)
	}
	if err := checkOwner(file, os.Getuid()+1); !errors.Is(err, ErrNotOwned) {
		t.Fatalf("checkOwner for another user = %v, want ErrNotOwned", err)
	}
}
