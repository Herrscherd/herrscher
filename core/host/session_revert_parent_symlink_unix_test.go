//go:build unix

package host

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestSessionRevertRefusesAParentSwappedForALinkOutsideTheRepo(t *testing.T) {
	work := revertSubFixture(t)
	file := filepath.Join(work, "sub", revertTracked)
	writeFile(t, file, "staged\n")
	gitIn(t.Context(), t, work, "add", "sub/"+revertTracked)
	writeFile(t, file, "seen\n")
	hash := gitOutput(t, work, "hash-object", "--", "sub/"+revertTracked)
	outside := t.TempDir()
	writeFile(t, filepath.Join(outside, revertTracked), "seen\n")
	seams := revertSeams{beforeFingerprint: func(string) {
		if err := os.RemoveAll(filepath.Join(work, "sub")); err != nil {
			t.Error(err)
		}
		if err := os.Symlink(outside, filepath.Join(work, "sub")); err != nil {
			t.Error(err)
		}
	}}

	_, err := runSessionRevertWith(t, alphaGitState(t, state.Session{Dir: work}), seams, "sub/"+revertTracked, hash)
	requireRevertRefusal(t, err, clitext.SessionRevertSymlink, "sub/"+revertTracked)
	if got := readRevertFile(t, filepath.Join(outside, revertTracked)); got != "seen\n" {
		t.Fatalf("outside file = %q, a revert must not read or write through a parent swapped for a link", got)
	}
	entries, err := os.ReadDir(outside)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("outside folder holds %d entries, want only the original file", len(entries))
	}
}
