//go:build linux

package sessiongit

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit/sessiongittest"
)

func TestRevertKeepsAWriteMadeDuringTheReplacement(t *testing.T) {
	work := revertFixture(t)
	file := filepath.Join(work, revertTracked)
	sessiongittest.WriteFile(t, file, "edited\n")
	hash := gitenvtest.Git(t, work, "hash-object", "--", revertTracked)
	seams := revertSeams{beforeRename: func(path string) {
		sessiongittest.WriteFile(t, path, "editor\n")
	}}

	_, err := revertWith(t, work, seams, revertTracked, hash)
	requireRefusal(t, err, ErrRevertStale)
	if got := sessiongittest.ReadFile(t, file); got != "editor\n" {
		t.Fatalf("worktree = %q, the concurrent write must survive the refused revert", got)
	}
	if temps := revertTempsUnder(t, work); len(temps) != 0 {
		t.Fatalf("temporary files left behind after a refused swap: %v", temps)
	}
}

func TestRevertRefusesAFileReplacedByAFolderBeforeTheExchange(t *testing.T) {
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
	requireRefusal(t, err, ErrRevertStale)
	if temps := revertTempsUnder(t, work); len(temps) != 0 {
		t.Fatalf("temporary files left behind after a folder was swapped in: %v", temps)
	}
}

func TestRevertKeepsAWriteMadeAfterTheSwap(t *testing.T) {
	work := revertFixture(t)
	file := filepath.Join(work, revertTracked)
	sessiongittest.WriteFile(t, file, "edited\n")
	hash := gitenvtest.Git(t, work, "hash-object", "--", revertTracked)
	seams := revertSeams{
		beforeRename: func(path string) { sessiongittest.WriteFile(t, path, "editor\n") },
		swapSeams:    swapSeams{afterSwap: func(path string) { sessiongittest.WriteFile(t, path, "late\n") }},
	}

	_, err := revertWith(t, work, seams, revertTracked, hash)
	temp := requireKeptRevert(t, err, ErrRevertKept, work)
	if got := sessiongittest.ReadFile(t, file); got != "editor\n" {
		t.Fatalf("worktree = %q, the concurrent write must be back in place", got)
	}
	if got := sessiongittest.ReadFile(t, temp); got != "late\n" {
		t.Fatalf("kept copy = %q, the write made during the swap must be kept", got)
	}
}

func TestRevertKeepsAWriteMadeAfterTheSettle(t *testing.T) {
	work := revertFixture(t)
	file := filepath.Join(work, revertTracked)
	sessiongittest.WriteFile(t, file, "edited\n")
	hash := gitenvtest.Git(t, work, "hash-object", "--", revertTracked)
	seams := revertSeams{swapSeams: swapSeams{beforeSettle: func(path string) { sessiongittest.WriteFile(t, path, "late\n") }}}

	_, err := revertWith(t, work, seams, revertTracked, hash)
	temp := requireKeptRevert(t, err, ErrRevertLateWrite, work)
	if got := sessiongittest.ReadFile(t, file); got != "late\n" {
		t.Fatalf("worktree = %q, the write made after the swap must not be overwritten", got)
	}
	if got := sessiongittest.ReadFile(t, temp); got != "edited\n" {
		t.Fatalf("kept copy = %q, the content read before the revert must be kept", got)
	}
}

func TestRevertKeepsTheConcurrentWriteWhenRestoreFails(t *testing.T) {
	work := revertFixture(t)
	file := filepath.Join(work, revertTracked)
	sessiongittest.WriteFile(t, file, "edited\n")
	hash := gitenvtest.Git(t, work, "hash-object", "--", revertTracked)
	seams := revertSeams{
		beforeRename: func(path string) { sessiongittest.WriteFile(t, path, "editor\n") },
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

	_, err := revertWith(t, work, seams, revertTracked, hash)
	temp := requireKeptRevert(t, err, ErrRevertRestoreFailed, work)
	if got := sessiongittest.ReadFile(t, file); got != revertCommitted {
		t.Fatalf("worktree = %q, the file must hold the last commit version when the restore fails", got)
	}
	if got := sessiongittest.ReadFile(t, temp); got != "editor\n" {
		t.Fatalf("kept copy = %q, the concurrent write must be kept", got)
	}
}

func requireKeptRevert(t *testing.T, err, reason error, work string) string {
	t.Helper()
	temps := revertTempsUnder(t, work)
	if len(temps) != 1 {
		t.Fatalf("kept copies = %v, want exactly one", temps)
	}
	kept, found := errors.AsType[*KeptError](err)
	if !found {
		t.Fatalf("error = %v, want one that names the kept copy", err)
	}
	if !errors.Is(kept.Reason, reason) || kept.Temp != filepath.Base(temps[0]) {
		t.Fatalf("error = %v with the copy %q, want %v with the copy %q", kept.Reason, kept.Temp, reason, filepath.Base(temps[0]))
	}
	return temps[0]
}
