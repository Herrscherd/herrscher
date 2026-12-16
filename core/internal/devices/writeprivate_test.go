package devices

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestWritePrivateLeavesOnlyTheTargetBehind(t *testing.T) {
	dir := t.TempDir()
	root := openTestRoot(t, dir)
	if err := writePrivate(root, "authority-key.pem", []byte("secret")); err != nil {
		t.Fatalf("writePrivate: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "authority-key.pem" {
		t.Fatalf("directory after a write holds %d entries, want only the target", len(entries))
	}
}

func TestWritePrivateRemovesItsTemporaryFileWhenTheRenameFails(t *testing.T) {
	dir := t.TempDir()
	root := openTestRoot(t, dir)
	if err := os.Mkdir(filepath.Join(dir, "authority-key.pem"), 0o700); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	err := writePrivate(root, "authority-key.pem", []byte("secret"))
	if !errors.Is(err, ErrAuthorityFiles) {
		t.Fatalf("writePrivate over a directory = %v, want ErrAuthorityFiles", err)
	}
	entries, readErr := os.ReadDir(dir)
	if readErr != nil {
		t.Fatalf("ReadDir: %v", readErr)
	}
	if len(entries) != 1 || !entries[0].IsDir() {
		t.Fatalf("directory after a failed rename holds %d entries, want only the directory", len(entries))
	}
}

func openTestRoot(t *testing.T, dir string) *os.Root {
	t.Helper()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := root.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	return root
}
