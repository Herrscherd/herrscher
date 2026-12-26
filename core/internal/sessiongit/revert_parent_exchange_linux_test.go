//go:build linux

package sessiongit

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/sessiongit/sessiongittest"
)

func TestRevertRefusesAParentSwappedForALinkBeforeTheExchange(t *testing.T) {
	work, hash := parentSwapFixture(t)
	outside := t.TempDir()
	sessiongittest.WriteFile(t, filepath.Join(outside, revertTracked), "seen\n")
	seams := revertSeams{beforeRename: func(string) {
		swapParentForOutsideLink(t, work, outside)
	}}

	_, err := revertWith(t, work, seams, "sub/"+revertTracked, hash)
	if got := sessiongittest.ReadFile(t, filepath.Join(outside, revertTracked)); got != "seen\n" {
		t.Fatalf("outside file = %q, the exchange must not write through a parent swapped for a link", got)
	}
	requireRefusal(t, err, ErrRevertFailed)
	if temps := revertTempsUnder(t, work); len(temps) != 0 {
		t.Fatalf("temporary files left behind: %v", temps)
	}
}

func TestRevertKeepsTheOldContentWhenTheParentIsSwappedAfterTheExchange(t *testing.T) {
	work, hash := parentSwapFixture(t)
	outside := t.TempDir()
	sessiongittest.WriteFile(t, filepath.Join(outside, revertTracked), "seen\n")
	seams := revertSeams{swapSeams: swapSeams{afterSwap: func(string) {
		swapParentForOutsideLink(t, work, outside)
	}}}

	_, err := revertWith(t, work, seams, "sub/"+revertTracked, hash)
	temp := requireKeptRevert(t, err, ErrRevertLateWrite, work)
	if got := sessiongittest.ReadFile(t, filepath.Join(outside, revertTracked)); got != "seen\n" {
		t.Fatalf("outside file = %q, the exchange must not write through a parent swapped for a link", got)
	}
	if got := sessiongittest.ReadFile(t, temp); got != "seen\n" {
		t.Fatalf("kept copy = %q, want the content read before the revert", got)
	}
}

func TestRevertKeepsTheOldContentWhenTheParentIsRecreatedAfterTheExchange(t *testing.T) {
	work, hash := parentSwapFixture(t)
	seams := revertSeams{swapSeams: swapSeams{afterSwap: func(string) {
		recreateParentAfterMove(t, work)
	}}}

	_, err := revertWith(t, work, seams, "sub/"+revertTracked, hash)
	temp := requireKeptRevert(t, err, ErrRevertLateWrite, work)
	if got := sessiongittest.ReadFile(t, temp); got != "seen\n" {
		t.Fatalf("kept copy = %q, want the content read before the revert", got)
	}
	if got := sessiongittest.ReadFile(t, filepath.Join(work, "sub.moved", revertTracked)); got != revertCommitted {
		t.Fatalf("moved folder file = %q, want the reverted content placed by the exchange", got)
	}
	if _, statErr := os.Stat(filepath.Join(work, "sub", revertTracked)); !os.IsNotExist(statErr) {
		t.Fatalf("recreated folder holds the tracked file: %v", statErr)
	}
}

func recreateParentAfterMove(t *testing.T, work string) {
	t.Helper()
	if err := os.Rename(filepath.Join(work, "sub"), filepath.Join(work, "sub.moved")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(work, "sub"), 0o750); err != nil {
		t.Fatal(err)
	}
}

func TestRevertRefusesAParentMovedAsideBeforeTheExchange(t *testing.T) {
	work, hash := parentSwapFixture(t)
	outside := t.TempDir()
	sessiongittest.WriteFile(t, filepath.Join(outside, revertTracked), "seen\n")
	seams := revertSeams{beforeRename: func(string) {
		moveParentAsideForOutsideLink(t, work, outside)
	}}

	_, err := revertWith(t, work, seams, "sub/"+revertTracked, hash)
	if got := sessiongittest.ReadFile(t, filepath.Join(outside, revertTracked)); got != "seen\n" {
		t.Fatalf("outside file = %q, the exchange must not write through a parent swapped for a link", got)
	}
	if got := sessiongittest.ReadFile(t, filepath.Join(work, "sub.moved", revertTracked)); got != "seen\n" {
		t.Fatalf("moved folder file = %q, the exchange must not run on a folder that is no longer named sub", got)
	}
	requireRefusal(t, err, ErrRevertFailed)
	if temps := revertTempsUnder(t, work); len(temps) != 0 {
		t.Fatalf("temporary files left behind: %v", temps)
	}
}

func moveParentAsideForOutsideLink(t *testing.T, work, outside string) {
	t.Helper()
	if err := os.Rename(filepath.Join(work, "sub"), filepath.Join(work, "sub.moved")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(work, "sub")); err != nil {
		t.Fatal(err)
	}
}

func TestRevertRefusesAParentSwappedForALinkInsideTheExchangeWindow(t *testing.T) {
	work, hash := parentSwapFixture(t)
	outside := t.TempDir()
	sessiongittest.WriteFile(t, filepath.Join(outside, revertTracked), "seen\n")
	seams := revertSeams{swapSeams: swapSeams{beforeExchange: func(string) {
		swapParentForOutsideLink(t, work, outside)
	}}}

	_, err := revertWith(t, work, seams, "sub/"+revertTracked, hash)
	if got := sessiongittest.ReadFile(t, filepath.Join(outside, revertTracked)); got != "seen\n" {
		t.Fatalf("outside file = %q, the exchange must not write through a parent swapped for a link", got)
	}
	requireRefusal(t, err, ErrRevertFailed)
	if temps := revertTempsUnder(t, work); len(temps) != 0 {
		t.Fatalf("temporary files left behind: %v", temps)
	}
}
