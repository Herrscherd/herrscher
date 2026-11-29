//go:build e2e && linux

package e2e_test

import (
	"bufio"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
	"time"
)

const readyTimeout = 10 * time.Second

func startReady(t *testing.T, cmd *exec.Cmd) *exec.Cmd {
	t.Helper()
	ready, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := ready.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	cmd.Stdout = write
	startErr := cmd.Start()
	if closeErr := write.Close(); closeErr != nil {
		t.Error(closeErr)
	}
	if startErr != nil {
		t.Fatal(startErr)
	}
	awaitReady(t, ready)
	return cmd
}

func awaitReady(tb testing.TB, ready *os.File) {
	tb.Helper()
	if err := ready.SetReadDeadline(time.Now().Add(readyTimeout)); err != nil {
		tb.Fatal(err)
	}
	line, err := bufio.NewReader(ready).ReadString('\n')
	if errors.Is(err, os.ErrDeadlineExceeded) {
		tb.Fatalf("no ready line within %s, so the process did not install its interrupt trap", readyTimeout)
	}
	if err != nil || line != "ready\n" {
		tb.Fatalf("the process did not install its interrupt trap: got %q, %v", line, err)
	}
}

const (
	listedWait = 5 * time.Second
	listedPoll = 5 * time.Millisecond
)

func startListed(t *testing.T, cmd *exec.Cmd, instance string) *exec.Cmd {
	t.Helper()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	awaitListed(t, cmd.Process.Pid, instance)
	return cmd
}

func awaitListed(t *testing.T, pid int, instance string) {
	t.Helper()
	deadline := time.Now().Add(listedWait)
	for {
		pids, err := processesIn(procRoot, instance)
		if err != nil {
			t.Fatal(err)
		}
		if slices.Contains(pids, pid) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("process %d never showed instance %s in its command line within %s", pid, instance, listedWait)
		}
		time.Sleep(listedPoll)
	}
}

func stopDaemon(tb testing.TB, daemon *exec.Cmd) {
	tb.Helper()
	if daemon.Process == nil || daemon.ProcessState != nil {
		return
	}
	if err := syscall.Kill(-daemon.Process.Pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
		tb.Error(err)
	}
	var exitErr *exec.ExitError
	if err := daemon.Wait(); err != nil && !errors.As(err, &exitErr) {
		tb.Error(err)
	}
}

func TestShimmedDaemonIsListedUntilItStops(t *testing.T) {
	instance := newTestInstance(t)
	dir := t.TempDir()
	if err := writeShim(dir); err != nil {
		t.Fatal(err)
	}
	if err := placeInstanceBinary(dir, instance, os.Args[0]); err != nil {
		t.Fatal(err)
	}
	daemon := exec.CommandContext(t.Context(), filepath.Join(dir, "herrscher"), "-test.run=^TestHelperNonDumpableProcess$")
	daemon.Env = append(os.Environ(), instanceEnv+"="+instance, nonDumpableHelperEnv+"=1")
	if err := daemon.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := daemon.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
			t.Error(err)
		}
	})
	awaitEnvironUnreadable(t, daemon.Process.Pid)
	listed, err := scanInstance(procRoot, instance)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 || listed[0].pid != daemon.Process.Pid {
		t.Fatalf("got %v, want the shimmed daemon %d listed while it runs", listed, daemon.Process.Pid)
	}
	if signalErr := daemon.Process.Signal(syscall.SIGINT); signalErr != nil {
		t.Fatal(signalErr)
	}
	if signo := stoppedBy(t, daemon); signo != syscall.SIGINT {
		t.Fatalf("shimmed daemon: got %v, want SIGINT", signo)
	}
	if waitErr := waitInstanceExit(instance, orphanExitWait); waitErr != nil {
		t.Fatal(waitErr)
	}
	listed, err = scanInstance(procRoot, instance)
	if err != nil || len(listed) != 0 {
		t.Fatalf("got %v, %v, want nothing of the instance left after the daemon stopped", listed, err)
	}
}
