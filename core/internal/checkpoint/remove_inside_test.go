package checkpoint

import (
	"errors"
	"os"
	"testing"

	"github.com/Herrscherd/herrscher/internal/localname"
)

func TestRemoveInsideRefusesANameOutsideTheWorktreeAsNotLocal(t *testing.T) {
	err := removeInside(t.TempDir(), "../escape")
	if !errors.Is(err, ErrOutsideWorktree) {
		t.Fatalf("removeInside = %v, want ErrOutsideWorktree", err)
	}
	if !errors.Is(err, localname.ErrNotLocal) {
		t.Fatalf("removeInside = %v, want localname.ErrNotLocal wrapped", err)
	}
}

func TestRemoveInsideRemovesALocalNameAndKeepsTheWorktree(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/gone.txt", []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := removeInside(dir, "gone.txt"); err != nil {
		t.Fatalf("removeInside = %v, want nil", err)
	}
	if _, err := os.Stat(dir + "/gone.txt"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("gone.txt still present: %v", err)
	}
}
