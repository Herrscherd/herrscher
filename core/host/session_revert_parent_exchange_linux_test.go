//go:build linux

package host

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestSessionRevertRefusesAParentSwappedForALinkBeforeTheExchange(t *testing.T) {
	work, hash := parentSwapFixture(t)
	outside := t.TempDir()
	writeFile(t, filepath.Join(outside, revertTracked), "seen\n")
	seams := revertSeams{beforeRename: func(string) {
		swapParentForOutsideLink(t, work, outside)
	}}

	_, err := runSessionRevertWith(t, alphaGitState(t, state.Session{Dir: work}), seams, "sub/"+revertTracked, hash)
	if got := readRevertFile(t, filepath.Join(outside, revertTracked)); got != "seen\n" {
		t.Fatalf("outside file = %q, the exchange must not write through a parent swapped for a link", got)
	}
	requireRevertRefusal(t, err, clitext.SessionRevertFailed, "sub/"+revertTracked)
	if temps := revertTempsUnder(t, work); len(temps) != 0 {
		t.Fatalf("temporary files left behind: %v", temps)
	}
}

func TestSessionRevertKeepsTheOldContentWhenTheParentIsSwappedAfterTheExchange(t *testing.T) {
	work, hash := parentSwapFixture(t)
	outside := t.TempDir()
	writeFile(t, filepath.Join(outside, revertTracked), "seen\n")
	seams := revertSeams{swapSeams: swapSeams{afterSwap: func(string) {
		swapParentForOutsideLink(t, work, outside)
	}}}

	_, err := runSessionRevertWith(t, alphaGitState(t, state.Session{Dir: work}), seams, "sub/"+revertTracked, hash)
	temps := revertTempsUnder(t, work)
	if len(temps) != 1 {
		t.Fatalf("kept copies = %v, want exactly one", temps)
	}
	params := clitext.Params{clitext.ParamName: "alpha", clitext.ParamPath: "sub/" + revertTracked, clitext.ParamTemp: filepath.Base(temps[0])}
	text, textErr := clitext.NewMessages().Text(i18n.English, clitext.SessionRevertLateWrite, params)
	if textErr != nil {
		t.Fatal(textErr)
	}
	if err == nil || err.Error() != text {
		t.Fatalf("error = %v, want %q", err, text)
	}
	if got := readRevertFile(t, filepath.Join(outside, revertTracked)); got != "seen\n" {
		t.Fatalf("outside file = %q, the exchange must not write through a parent swapped for a link", got)
	}
	if got := readRevertFile(t, temps[0]); got != "seen\n" {
		t.Fatalf("kept copy = %q, want the content read before the revert", got)
	}
}

func TestSessionRevertKeepsTheOldContentWhenTheParentIsRecreatedAfterTheExchange(t *testing.T) {
	work, hash := parentSwapFixture(t)
	seams := revertSeams{swapSeams: swapSeams{afterSwap: func(string) {
		recreateParentAfterMove(t, work)
	}}}

	_, err := runSessionRevertWith(t, alphaGitState(t, state.Session{Dir: work}), seams, "sub/"+revertTracked, hash)
	temps := revertTempsUnder(t, work)
	if len(temps) != 1 {
		t.Fatalf("kept copies = %v, want exactly one", temps)
	}
	params := clitext.Params{clitext.ParamName: "alpha", clitext.ParamPath: "sub/" + revertTracked, clitext.ParamTemp: filepath.Base(temps[0])}
	text, textErr := clitext.NewMessages().Text(i18n.English, clitext.SessionRevertLateWrite, params)
	if textErr != nil {
		t.Fatal(textErr)
	}
	if err == nil || err.Error() != text {
		t.Fatalf("error = %v, want %q", err, text)
	}
	if got := readRevertFile(t, temps[0]); got != "seen\n" {
		t.Fatalf("kept copy = %q, want the content read before the revert", got)
	}
	if got := readRevertFile(t, filepath.Join(work, "sub.moved", revertTracked)); got != revertCommitted {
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

func TestSessionRevertRefusesAParentMovedAsideBeforeTheExchange(t *testing.T) {
	work, hash := parentSwapFixture(t)
	outside := t.TempDir()
	writeFile(t, filepath.Join(outside, revertTracked), "seen\n")
	seams := revertSeams{beforeRename: func(string) {
		moveParentAsideForOutsideLink(t, work, outside)
	}}

	_, err := runSessionRevertWith(t, alphaGitState(t, state.Session{Dir: work}), seams, "sub/"+revertTracked, hash)
	if got := readRevertFile(t, filepath.Join(outside, revertTracked)); got != "seen\n" {
		t.Fatalf("outside file = %q, the exchange must not write through a parent swapped for a link", got)
	}
	if got := readRevertFile(t, filepath.Join(work, "sub.moved", revertTracked)); got != "seen\n" {
		t.Fatalf("moved folder file = %q, the exchange must not run on a folder that is no longer named sub", got)
	}
	requireRevertRefusal(t, err, clitext.SessionRevertFailed, "sub/"+revertTracked)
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

func TestSessionRevertRefusesAParentSwappedForALinkInsideTheExchangeWindow(t *testing.T) {
	work, hash := parentSwapFixture(t)
	outside := t.TempDir()
	writeFile(t, filepath.Join(outside, revertTracked), "seen\n")
	seams := revertSeams{swapSeams: swapSeams{beforeExchange: func(string) {
		swapParentForOutsideLink(t, work, outside)
	}}}

	_, err := runSessionRevertWith(t, alphaGitState(t, state.Session{Dir: work}), seams, "sub/"+revertTracked, hash)
	if got := readRevertFile(t, filepath.Join(outside, revertTracked)); got != "seen\n" {
		t.Fatalf("outside file = %q, the exchange must not write through a parent swapped for a link", got)
	}
	requireRevertRefusal(t, err, clitext.SessionRevertFailed, "sub/"+revertTracked)
	if temps := revertTempsUnder(t, work); len(temps) != 0 {
		t.Fatalf("temporary files left behind: %v", temps)
	}
}
