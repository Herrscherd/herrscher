//go:build unix

package host

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func parentSwapFixture(t *testing.T) (string, string) {
	t.Helper()
	work := revertSubFixture(t)
	file := filepath.Join(work, "sub", revertTracked)
	writeFile(t, file, "staged\n")
	gitIn(t.Context(), t, work, "add", "sub/"+revertTracked)
	writeFile(t, file, "seen\n")
	return work, gitOutput(t, work, "hash-object", "--", "sub/"+revertTracked)
}

func swapParentForOutsideLink(t *testing.T, work, outside string) {
	t.Helper()
	if err := os.RemoveAll(filepath.Join(work, "sub")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(work, "sub")); err != nil {
		t.Fatal(err)
	}
}

func TestSessionRevertRefusesAParentSwappedForALinkOutsideTheRepo(t *testing.T) {
	work, hash := parentSwapFixture(t)
	outside := t.TempDir()
	writeFile(t, filepath.Join(outside, revertTracked), "seen\n")
	seams := revertSeams{beforeFingerprint: func(string) {
		swapParentForOutsideLink(t, work, outside)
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

func TestSessionRevertRefusesAParentSwappedForALinkBeforeTheFolderCheck(t *testing.T) {
	work, hash := parentSwapFixture(t)
	outside := t.TempDir()
	writeFile(t, filepath.Join(outside, revertTracked), "seen\n")
	seams := revertSeams{beforeFolder: func(string) {
		swapParentForOutsideLink(t, work, outside)
	}}

	_, err := runSessionRevertWith(t, alphaGitState(t, state.Session{Dir: work}), seams, "sub/"+revertTracked, hash)
	requireRevertRefusal(t, err, clitext.SessionRevertSymlink, "sub/"+revertTracked)
	if got := readRevertFile(t, filepath.Join(outside, revertTracked)); got != "seen\n" {
		t.Fatalf("outside file = %q, a revert must not write through a parent swapped for a link", got)
	}
	if temps := revertTempsUnder(t, outside); len(temps) != 0 {
		t.Fatalf("temporary files left outside the repo: %v", temps)
	}
}

func TestSessionRevertRefusesAParentRemovedBeforeTheFolderCheck(t *testing.T) {
	work, hash := parentSwapFixture(t)
	seams := revertSeams{beforeFolder: func(string) {
		if err := os.RemoveAll(filepath.Join(work, "sub")); err != nil {
			t.Fatal(err)
		}
	}}

	_, err := runSessionRevertWith(t, alphaGitState(t, state.Session{Dir: work}), seams, "sub/"+revertTracked, hash)
	requireRevertRefusal(t, err, clitext.SessionRevertStale, "sub/"+revertTracked)
	if temps := revertTempsUnder(t, work); len(temps) != 0 {
		t.Fatalf("temporary files left behind after a refusal: %v", temps)
	}
}
