//go:build e2e && linux

package e2e_test

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

const (
	nonDumpableHelperEnv = "HERRSCHER_E2E_NON_DUMPABLE_HELPER"
	relaunchArg          = "relaunch"
)

func TestHelperNonDumpableProcess(t *testing.T) {
	if os.Getenv(nonDumpableHelperEnv) != "1" {
		t.Skip("runs only as the child of TestReapInstanceFindsANonDumpableProcess")
	}
	if err := unix.Prctl(unix.PR_SET_DUMPABLE, 0, 0, 0, 0); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(os.Args, relaunchArg) {
		executable, exeErr := os.Executable()
		if exeErr != nil {
			t.Fatal(exeErr)
		}
		relaunched := exec.CommandContext(t.Context(), executable, "-test.run=^TestHelperNonDumpableProcess$")
		if startErr := relaunched.Start(); startErr != nil {
			t.Fatal(startErr)
		}
	}
	time.Sleep(time.Minute)
}

func TestProcessRelaunchedByTheDaemonIsListed(t *testing.T) {
	instance := newTestInstance(t)
	dir := t.TempDir()
	if err := writeShim(dir); err != nil {
		t.Fatal(err)
	}
	if err := placeInstanceBinary(dir, instance, os.Args[0]); err != nil {
		t.Fatal(err)
	}
	daemon := exec.CommandContext(t.Context(), filepath.Join(dir, "herrscher"), "-test.run=^TestHelperNonDumpableProcess$", relaunchArg)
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
	pids := awaitProcessesIn(t, instance, 2)
	child, found := otherPid(pids, daemon.Process.Pid)
	if !found {
		t.Fatalf("got %v, want the daemon %d and the child it relaunched", pids, daemon.Process.Pid)
	}
	if killErr := syscall.Kill(child, syscall.SIGKILL); killErr != nil {
		t.Fatal(killErr)
	}
	if signalErr := daemon.Process.Signal(syscall.SIGINT); signalErr != nil {
		t.Fatal(signalErr)
	}
	if signo := stoppedBy(t, daemon); signo != syscall.SIGINT {
		t.Fatalf("daemon relaunching a child: got %v, want SIGINT", signo)
	}
	if waitErr := waitInstanceExit(instance, orphanExitWait); waitErr != nil {
		t.Fatal(waitErr)
	}
}

func awaitProcessesIn(t *testing.T, instance string, want int) []int {
	t.Helper()
	deadline := time.Now().Add(readyTimeout)
	for {
		pids, err := processesIn(procRoot, instance)
		if err != nil {
			t.Fatal(err)
		}
		if len(pids) == want {
			return pids
		}
		if time.Now().After(deadline) {
			t.Fatalf("got %v, want %d processes of the instance", pids, want)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func otherPid(pids []int, self int) (int, bool) {
	if !slices.Contains(pids, self) {
		return 0, false
	}
	for _, pid := range pids {
		if pid != self {
			return pid, true
		}
	}
	return 0, false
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
