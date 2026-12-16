//go:build linux

package host

import (
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestSessionRevertKeepsAWriteMadeDuringTheReplacement(t *testing.T) {
	work := revertFixture(t)
	file := filepath.Join(work, revertTracked)
	writeFile(t, file, "edited\n")
	hash := gitOutput(t, work, "hash-object", "--", revertTracked)
	seams := revertSeams{beforeRename: func(path string) {
		writeFile(t, path, "editor\n")
	}}

	_, err := runSessionRevertWith(t, alphaGitState(t, state.Session{Dir: work}), seams, revertTracked, hash)
	requireRevertRefusal(t, err, clitext.SessionRevertStale, revertTracked)
	if got := readRevertFile(t, file); got != "editor\n" {
		t.Fatalf("worktree = %q, the concurrent write must survive the refused revert", got)
	}
	if temps := revertTempsUnder(t, work); len(temps) != 0 {
		t.Fatalf("temporary files left behind after a refused swap: %v", temps)
	}
}
