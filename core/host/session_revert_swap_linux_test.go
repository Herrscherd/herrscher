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

func TestSessionRevertRefusesAFileReplacedByAFolderBeforeTheExchange(t *testing.T) {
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
	requireRevertRefusal(t, err, clitext.SessionRevertStale, revertTracked)
	if temps := revertTempsUnder(t, work); len(temps) != 0 {
		t.Fatalf("temporary files left behind after a folder was swapped in: %v", temps)
	}
}

func TestSessionRevertKeepsAWriteMadeAfterTheSwap(t *testing.T) {
	work := revertFixture(t)
	file := filepath.Join(work, revertTracked)
	writeFile(t, file, "edited\n")
	hash := gitOutput(t, work, "hash-object", "--", revertTracked)
	seams := revertSeams{
		beforeRename: func(path string) { writeFile(t, path, "editor\n") },
		swapSeams:    swapSeams{afterSwap: func(path string) { writeFile(t, path, "late\n") }},
	}

	_, err := runSessionRevertWith(t, alphaGitState(t, state.Session{Dir: work}), seams, revertTracked, hash)
	temp := requireKeptRevert(t, err, clitext.SessionRevertKept, work)
	if got := readRevertFile(t, file); got != "editor\n" {
		t.Fatalf("worktree = %q, the concurrent write must be back in place", got)
	}
	if got := readRevertFile(t, temp); got != "late\n" {
		t.Fatalf("kept copy = %q, the write made during the swap must be kept", got)
	}
}

func TestSessionRevertKeepsAWriteMadeAfterTheSettle(t *testing.T) {
	work := revertFixture(t)
	file := filepath.Join(work, revertTracked)
	writeFile(t, file, "edited\n")
	hash := gitOutput(t, work, "hash-object", "--", revertTracked)
	seams := revertSeams{swapSeams: swapSeams{beforeSettle: func(path string) { writeFile(t, path, "late\n") }}}

	_, err := runSessionRevertWith(t, alphaGitState(t, state.Session{Dir: work}), seams, revertTracked, hash)
	temp := requireKeptRevert(t, err, clitext.SessionRevertLateWrite, work)
	if got := readRevertFile(t, file); got != "late\n" {
		t.Fatalf("worktree = %q, the write made after the swap must not be overwritten", got)
	}
	if got := readRevertFile(t, temp); got != "edited\n" {
		t.Fatalf("kept copy = %q, the content read before the revert must be kept", got)
	}
}

func TestSessionRevertKeepsTheConcurrentWriteWhenRestoreFails(t *testing.T) {
	work := revertFixture(t)
	file := filepath.Join(work, revertTracked)
	writeFile(t, file, "edited\n")
	hash := gitOutput(t, work, "hash-object", "--", revertTracked)
	seams := revertSeams{
		beforeRename: func(path string) { writeFile(t, path, "editor\n") },
		swapSeams: swapSeams{beforeRestore: func(path string) {
			if err := os.Chmod(filepath.Dir(path), 0o500); err != nil {
				t.Fatal(err)
			}
		}},
	}
	t.Cleanup(func() {
		if err := os.Chmod(work, 0o750); err != nil {
			t.Error(err)
		}
	})

	_, err := runSessionRevertWith(t, alphaGitState(t, state.Session{Dir: work}), seams, revertTracked, hash)
	temp := requireKeptRevert(t, err, clitext.SessionRevertRestoreFailed, work)
	if got := readRevertFile(t, file); got != revertCommitted {
		t.Fatalf("worktree = %q, the file must hold the last commit version when the restore fails", got)
	}
	if got := readRevertFile(t, temp); got != "editor\n" {
		t.Fatalf("kept copy = %q, the concurrent write must be kept", got)
	}
}

func requireKeptRevert(t *testing.T, err error, key clitext.Key, work string) string {
	t.Helper()
	temps := revertTempsUnder(t, work)
	if len(temps) != 1 {
		t.Fatalf("kept copies = %v, want exactly one", temps)
	}
	if err == nil {
		t.Fatal("revert succeeded, want a refusal")
	}
	params := clitext.Params{clitext.ParamName: "alpha", clitext.ParamPath: revertTracked, clitext.ParamTemp: filepath.Base(temps[0])}
	text, textErr := clitext.NewMessages().Text(i18n.English, key, params)
	if textErr != nil {
		t.Fatal(textErr)
	}
	if err.Error() != text {
		t.Fatalf("error = %q, want %q", err.Error(), text)
	}
	return temps[0]
}
