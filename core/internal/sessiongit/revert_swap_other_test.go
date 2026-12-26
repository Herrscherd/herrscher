//go:build !linux

package sessiongit

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit/sessiongittest"
)

func TestRevertRenameFailureLeavesNoTemporaryFile(t *testing.T) {
	work := revertFixture(t)
	file := filepath.Join(work, revertTracked)
	sessiongittest.WriteFile(t, file, "edited\n")
	hash := gitenvtest.Git(t, work, "hash-object", "--", revertTracked)
	seams := revertSeams{beforeRename: func(path string) {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(path, 0o750); err != nil {
			t.Fatal(err)
		}
		sessiongittest.WriteFile(t, filepath.Join(path, "inner.txt"), "inner\n")
	}}

	_, err := revertWith(t, work, seams, revertTracked, hash)
	requireRefusal(t, err, ErrRevertFailed)
	if temps := revertTempsUnder(t, work); len(temps) != 0 {
		t.Fatalf("temporary files left behind after a failed rename: %v", temps)
	}
}
