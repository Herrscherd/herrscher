//go:build unix

package vault

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestKeyFileThatIsALinkIsRefused(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "real.key")
	if err := os.WriteFile(target, make([]byte, keyBytes), fileMode); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, keyFileName)); err != nil {
		t.Fatal(err)
	}
	if _, err := readKey(rootAt(t, dir), keyFileName); !errors.Is(err, ErrKeyNotRegular) {
		t.Fatalf("readKey through a symbolic link: %v, want ErrKeyNotRegular", err)
	}
}
