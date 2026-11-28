//go:build e2e && linux

package e2e_test

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

const nonDumpableHelperEnv = "HERRSCHER_E2E_NON_DUMPABLE_HELPER"

func TestHelperNonDumpableProcess(t *testing.T) {
	if os.Getenv(nonDumpableHelperEnv) != "1" {
		t.Skip("runs only as the child of TestReapInstanceFindsANonDumpableProcess")
	}
	if err := unix.Prctl(unix.PR_SET_DUMPABLE, 0, 0, 0, 0); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Minute)
}

func TestReapInstanceFindsANonDumpableProcess(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads the environment of every process, so nothing is hidden from it")
	}
	instance := newTestInstance(t)
	child := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestHelperNonDumpableProcess$", instanceToken(instance))
	child.Env = append(os.Environ(), nonDumpableHelperEnv+"=1")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := child.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
			t.Error(err)
		}
	})
	awaitEnvironUnreadable(t, child.Process.Pid)
	stopped, survivors, err := reapInstance(procRoot, instance, reapGrace)
	if err != nil {
		t.Fatal(err)
	}
	if len(stopped) != 1 || len(survivors) != 0 {
		t.Fatalf("got stopped %q and survivors %q, want the non-dumpable process stopped", stopped, survivors)
	}
	if signo := stoppedBy(t, child); signo != syscall.SIGINT {
		t.Fatalf("non-dumpable process: got %v, want SIGINT", signo)
	}
}

func awaitEnvironUnreadable(t *testing.T, pid int) {
	t.Helper()
	path := procRoot + "/" + strconv.Itoa(pid) + "/environ"
	deadline := time.Now().Add(readyTimeout)
	for {
		_, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrPermission) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the helper %d stayed dumpable: its environment is still readable (err=%v)", pid, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
