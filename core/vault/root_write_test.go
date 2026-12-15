package vault

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestOpenedVaultRefusesAWriteOutsideEdit(t *testing.T) {
	_, dir := openWritable(t)
	opened, err := Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := opened.Set("arbor-main", "api_key", sentinel); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("a write on an opened vault = %v, want ErrReadOnly", err)
	}
}

func TestStateWritesStayInTheHeldRootWhenTheDirectoryIsSwapped(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a directory with an open handle cannot be renamed on Windows")
	}
	keyringDown(t)
	base := t.TempDir()
	dir := filepath.Join(base, "vault")
	decoy := filepath.Join(base, "decoy")
	if err := os.Mkdir(decoy, dirMode); err != nil {
		t.Fatal(err)
	}
	err := Edit(t.Context(), dir, true, func(v *Vault) error {
		if err := v.Set("arbor-main", "api_key", sentinel); err != nil {
			return err
		}
		if err := os.Rename(dir, filepath.Join(base, "moved")); err != nil {
			return err
		}
		if err := os.Symlink(decoy, dir); err != nil {
			return err
		}
		return v.Rotate(t.Context())
	})
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(decoy)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("state writes followed the swapped link into the decoy directory: %d file(s) there", len(entries))
	}
	if _, err := os.Stat(filepath.Join(base, "moved", fileName)); err != nil {
		t.Fatalf("the vault file was not written in the directory the root holds: %v", err)
	}
}
