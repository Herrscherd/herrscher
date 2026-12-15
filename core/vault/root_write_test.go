package vault

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestWriteAfterEditFailsOnTheClosedVault(t *testing.T) {
	keyringDown(t)
	dir := t.TempDir()
	var held *Editor
	if err := Edit(t.Context(), dir, true, func(e *Editor) error {
		held = e
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := held.Set("arbor-main", "api_key", sentinel); !errors.Is(err, fs.ErrClosed) {
		t.Fatalf("a write after Edit returned = %v, want fs.ErrClosed", err)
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
	err := Edit(t.Context(), dir, true, func(v *Editor) error {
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

func TestVaultReadsStayInTheHeldRootWhenTheDirectoryIsSwapped(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a directory with an open handle cannot be renamed on Windows")
	}
	keyringDown(t)
	base := t.TempDir()
	dir := filepath.Join(base, "vault")
	decoy := filepath.Join(base, "decoy")
	if err := Edit(t.Context(), dir, true, func(v *Editor) error {
		return v.Set("arbor-main", "api_key", sentinel)
	}); err != nil {
		t.Fatal(err)
	}
	root := rootAt(t, dir)
	wantKey, err := readKey(root, keyFileName)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(decoy, dirMode); err != nil {
		t.Fatal(err)
	}
	decoyKey := make([]byte, keyBytes)
	for i := range decoyKey {
		decoyKey[i] = 0xff
	}
	if err = os.WriteFile(filepath.Join(decoy, keyFileName), decoyKey, fileMode); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(decoy, fileName), []byte(fmt.Sprintf(`{"version":%d,"entries":{}}`, FormatVersion)), fileMode); err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(dir, filepath.Join(base, "moved")); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(decoy, dir); err != nil {
		t.Fatal(err)
	}
	gotKey, err := readKey(root, keyFileName)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotKey, wantKey) {
		t.Fatal("the key was read through the swapped link instead of the held directory")
	}
	stored, err := readFile(root, fileName)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := stored.Entries["arbor-main"]; !ok {
		t.Fatal("the vault file was read through the swapped link instead of the held directory")
	}
}
