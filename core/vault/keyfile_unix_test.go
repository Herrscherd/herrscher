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
	link := filepath.Join(dir, keyFileName)
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if _, err := readKey(link); !errors.Is(err, ErrKeyNotRegular) {
		t.Fatalf("readKey through a symbolic link: %v, want ErrKeyNotRegular", err)
	}
}
