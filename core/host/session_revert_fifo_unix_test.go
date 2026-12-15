//go:build unix

package host

import (
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestSessionRevertRefusesAFifoSwappedInBeforeTheRead(t *testing.T) {
	work := revertFixture(t)
	file := filepath.Join(work, revertTracked)
	writeFile(t, file, "staged\n")
	gitIn(t.Context(), t, work, "add", revertTracked)
	writeFile(t, file, "seen\n")
	hash := gitOutput(t, work, "hash-object", "--", revertTracked)
	seams := revertSeams{beforeRootOpen: func(path string) {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := syscall.Mkfifo(path, 0o600); err != nil {
			t.Fatal(err)
		}
		go writeToFifo(path, "seen\n")
	}}

	_, err := runSessionRevertWith(t, alphaGitState(t, state.Session{Dir: work}), seams, revertTracked, hash)
	requireRevertRefusal(t, err, clitext.SessionRevertStale, revertTracked)
	info, err := os.Lstat(file)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Type() != fs.ModeNamedPipe {
		t.Fatalf("path holds %v, a refused revert must not replace the FIFO", info.Mode())
	}
}

func TestSessionRevertRefusesAFileReplacedBeforeTheRead(t *testing.T) {
	work := revertFixture(t)
	file := filepath.Join(work, revertTracked)
	writeFile(t, file, "staged\n")
	gitIn(t.Context(), t, work, "add", revertTracked)
	writeFile(t, file, "seen\n")
	hash := gitOutput(t, work, "hash-object", "--", revertTracked)
	seams := revertSeams{beforeRootOpen: func(path string) {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		writeFile(t, path, "seen\n")
	}}

	_, err := runSessionRevertWith(t, alphaGitState(t, state.Session{Dir: work}), seams, revertTracked, hash)
	requireRevertRefusal(t, err, clitext.SessionRevertStale, revertTracked)
	if got := readRevertFile(t, file); got != "seen\n" {
		t.Fatalf("replacement = %q, a refused revert must not touch it", got)
	}
}

func writeToFifo(path, content string) {
	writer, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return
	}
	if _, err := writer.WriteString(content); err != nil {
		return
	}
	if err := writer.Close(); err != nil {
		return
	}
}
