//go:build unix

package host

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const fifoRevertDeadline = 5 * time.Second

func TestSessionRevertRefusesAFifoWithoutWriterWithinADeadline(t *testing.T) {
	work := revertFixture(t)
	file := filepath.Join(work, revertTracked)
	writeFile(t, file, "staged\n")
	gitIn(t.Context(), t, work, "add", revertTracked)
	writeFile(t, file, "seen\n")
	hash := gitOutput(t, work, "hash-object", "--", revertTracked)
	seams := revertSeams{beforeRootOpen: func(path string) {
		if err := replaceWithFifo(path); err != nil {
			t.Error(err)
		}
	}}
	reg := revertRegistry(t, alphaGitState(t, state.Session{Dir: work}), seams)
	argv := []string{nsSession, "revert", "--name=alpha", "--path=" + revertTracked, "--hash=" + hash}
	done := make(chan error, 1)
	go func() {
		_, err := reg.Dispatch(t.Context(), argv)
		done <- err
	}()
	select {
	case err := <-done:
		requireRevertRefusal(t, err, clitext.SessionRevertStale, revertTracked)
	case <-time.After(fifoRevertDeadline):
		releaseFifoReader(t, file)
		t.Fatalf("revert blocked on a FIFO without a writer, then returned %v", <-done)
	}
}

func TestSessionRevertRefusesAFifoSwappedInBeforeTheRead(t *testing.T) {
	work := revertFixture(t)
	file := filepath.Join(work, revertTracked)
	writeFile(t, file, "staged\n")
	gitIn(t.Context(), t, work, "add", revertTracked)
	writeFile(t, file, "seen\n")
	hash := gitOutput(t, work, "hash-object", "--", revertTracked)
	seams := revertSeams{beforeRootOpen: func(path string) {
		if err := replaceWithFifo(path); err != nil {
			t.Error(err)
			return
		}
		reader, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
		if err != nil {
			t.Error(err)
			return
		}
		written := make(chan error, 1)
		go func() {
			written <- writeToFifo(path, "seen\n")
		}()
		t.Cleanup(func() {
			writeErr := <-written
			if closeErr := reader.Close(); closeErr != nil {
				t.Error(closeErr)
			}
			if writeErr != nil {
				t.Error(writeErr)
			}
		})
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

func TestSessionRevertRefusesAFifoSwappedInBeforeTheFingerprint(t *testing.T) {
	work := revertFixture(t)
	file := filepath.Join(work, revertTracked)
	writeFile(t, file, "staged\n")
	gitIn(t.Context(), t, work, "add", revertTracked)
	writeFile(t, file, "seen\n")
	hash := gitOutput(t, work, "hash-object", "--", revertTracked)
	seams := revertSeams{beforeFingerprint: func(path string) {
		if err := replaceWithFifo(path); err != nil {
			t.Error(err)
		}
	}}
	reg := revertRegistry(t, alphaGitState(t, state.Session{Dir: work}), seams)
	argv := []string{nsSession, "revert", "--name=alpha", "--path=" + revertTracked, "--hash=" + hash}
	done := make(chan error, 1)
	go func() {
		_, err := reg.Dispatch(t.Context(), argv)
		done <- err
	}()
	select {
	case err := <-done:
		requireRevertRefusal(t, err, clitext.SessionRevertStale, revertTracked)
	case <-time.After(fifoRevertDeadline):
		releaseFifoReader(t, file)
		t.Fatal("revert blocked hashing a FIFO swapped in before the fingerprint check")
	}
}

func replaceWithFifo(path string) error {
	if err := os.Remove(path); err != nil {
		return err
	}
	return syscall.Mkfifo(path, 0o600)
}

func releaseFifoReader(t *testing.T, path string) {
	t.Helper()
	writer, err := os.OpenFile(path, os.O_WRONLY|syscall.O_NONBLOCK, 0)
	if errors.Is(err, syscall.ENXIO) {
		return
	}
	if err != nil {
		t.Error(err)
		return
	}
	if err := writer.Close(); err != nil {
		t.Error(err)
	}
}

func writeToFifo(path, content string) error {
	writer, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	_, writeErr := writer.WriteString(content)
	return errors.Join(writeErr, writer.Close())
}
