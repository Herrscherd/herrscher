//go:build !linux

package host

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestSessionRevertRenameFailureLeavesNoTemporaryFile(t *testing.T) {
	work := revertFixture(t)
	file := filepath.Join(work, revertTracked)
	writeFile(t, file, "edited\n")
	hash := gitOutput(t, work, "hash-object", "--", revertTracked)
	seams := revertSeams{beforeRename: func(path string) {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(path, 0o750); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(path, "inner.txt"), "inner\n")
	}}

	_, err := runSessionRevertWith(t, alphaGitState(t, state.Session{Dir: work}), seams, revertTracked, hash)
	requireRevertRefusal(t, err, clitext.SessionRevertFailed, revertTracked)
	if temps := revertTempsUnder(t, work); len(temps) != 0 {
		t.Fatalf("temporary files left behind after a failed rename: %v", temps)
	}
}
