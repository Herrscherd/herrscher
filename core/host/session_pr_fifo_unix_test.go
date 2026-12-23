//go:build unix

package host

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestPRFileRefusesANonRegularFileWithoutBlocking(t *testing.T) {
	dir := prFixtureRepo(t)
	fifo := filepath.Join(dir, "pipe")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	reg := prRegistry(t, prState(t, dir, ""), refusingOpener(t))

	done := make(chan error, 1)
	go func() {
		_, err := runPR(t, reg, verbPRFile, "--name", "alpha", "--path", "pipe", "--line", "2", "--json")
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("file accepted a named pipe")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("file blocked on a named pipe")
	}
}

func TestCheckFileLineRefusesAFifoSwappedInBeforeOpen(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(path, []byte("one\ntwo\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	swapForFifo := func() {
		if err := os.Remove(path); err != nil {
			t.Errorf("remove: %v", err)
		}
		if err := syscall.Mkfifo(path, 0o600); err != nil {
			t.Errorf("mkfifo: %v", err)
		}
	}
	prs := sessionPRs{messages: clitext.NewMessages()}

	done := make(chan error, 1)
	go func() {
		done <- prs.checkFileLine(context.Background(), i18n.English, "notes.txt", path, 2, swapForFifo)
	}()
	select {
	case err := <-done:
		if !errors.Is(err, errSessionPRFileNotRegular) {
			t.Fatalf("checkFileLine on a fifo swapped in before the open = %v, want the not-regular refusal", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("checkFileLine blocked on a fifo swapped in before the open")
	}
}
