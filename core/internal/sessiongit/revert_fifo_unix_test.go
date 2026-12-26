//go:build unix

package sessiongit

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit/sessiongittest"
)

const fifoRevertDeadline = 5 * time.Second

func TestRevertRefusesAFifoWithoutWriterWithinADeadline(t *testing.T) {
	work, file, hash := fifoRevertFixture(t)
	seams := revertSeams{beforeRootOpen: func(path string) {
		if err := replaceWithFifo(path); err != nil {
			t.Error(err)
		}
	}}
	requireFifoRefusalWithinDeadline(t, work, file, hash, seams)
}

func TestRevertRefusesAFifoSwappedInBeforeTheRead(t *testing.T) {
	work, file, hash := fifoRevertFixture(t)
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

	_, err := revertWith(t, work, seams, revertTracked, hash)
	requireRefusal(t, err, ErrRevertStale)
	info, err := os.Lstat(file)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Type() != fs.ModeNamedPipe {
		t.Fatalf("path holds %v, a refused revert must not replace the FIFO", info.Mode())
	}
}

func TestRevertRefusesAFileReplacedBeforeTheRead(t *testing.T) {
	work := revertFixture(t)
	file := filepath.Join(work, revertTracked)
	sessiongittest.WriteFile(t, file, "staged\n")
	gitenvtest.Git(t, work, "add", revertTracked)
	sessiongittest.WriteFile(t, file, "seen\n")
	hash := gitenvtest.Git(t, work, "hash-object", "--", revertTracked)
	seams := revertSeams{beforeRootOpen: func(path string) {
		replacement := path + ".replacement"
		sessiongittest.WriteFile(t, replacement, "seen\n")
		if err := os.Rename(replacement, path); err != nil {
			t.Fatal(err)
		}
	}}

	_, err := revertWith(t, work, seams, revertTracked, hash)
	requireRefusal(t, err, ErrRevertStale)
	if got := sessiongittest.ReadFile(t, file); got != "seen\n" {
		t.Fatalf("replacement = %q, a refused revert must not touch it", got)
	}
}

func TestRevertRefusesAFifoSwappedInBeforeTheFingerprint(t *testing.T) {
	work, file, hash := fifoRevertFixture(t)
	seams := revertSeams{beforeFingerprint: func(path string) {
		if err := replaceWithFifo(path); err != nil {
			t.Error(err)
		}
	}}
	requireFifoRefusalWithinDeadline(t, work, file, hash, seams)
}

func fifoRevertFixture(t *testing.T) (string, string, string) {
	t.Helper()
	work := revertFixture(t)
	file := filepath.Join(work, revertTracked)
	sessiongittest.WriteFile(t, file, "staged\n")
	gitenvtest.Git(t, work, "add", revertTracked)
	sessiongittest.WriteFile(t, file, "seen\n")
	return work, file, gitenvtest.Git(t, work, "hash-object", "--", revertTracked)
}

func requireFifoRefusalWithinDeadline(t *testing.T, work, file, hash string, seams revertSeams) {
	t.Helper()
	done := make(chan error, 1)
	go func() {
		_, err := revertWith(t, work, seams, revertTracked, hash)
		done <- err
	}()
	select {
	case err := <-done:
		requireRefusal(t, err, ErrRevertStale)
	case <-time.After(fifoRevertDeadline):
		releaseFifoReader(t, file)
		t.Fatalf("revert blocked on a FIFO, then returned %v", <-done)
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
