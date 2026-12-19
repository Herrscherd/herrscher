//go:build !windows

package supervisor

import (
	"errors"
	"os/exec"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

type fakeMemory struct {
	before, after memoryCounters
}

func (f fakeMemory) watch(int) (func() (memoryCounters, bool), bool) {
	reads := 0
	return func() (memoryCounters, bool) {
		reads++
		if reads == 1 {
			return f.before, true
		}
		return f.after, true
	}, true
}

type absentMemory struct{}

func (absentMemory) watch(int) (func() (memoryCounters, bool), bool) {
	return nil, false
}

func shell(t *testing.T, script string) *exec.Cmd {
	t.Helper()
	return exec.CommandContext(t.Context(), "sh", "-c", script)
}

func TestASigkillWithoutAnOOMKillIsAnOrdinaryExit(t *testing.T) {
	s := &Supervisor{memory: fakeMemory{before: memoryCounters{oomKills: 3}, after: memoryCounters{oomKills: 3}}}
	err := s.runWatched(shell(t, "kill -9 $$"))
	var ceiling *MemoryCeilingError
	if errors.As(err, &ceiling) {
		t.Fatalf("a SIGKILL with no oom_kill counted became a memory ceiling: %v", err)
	}
	if !killedBySIGKILL(err) {
		t.Fatalf("the ordinary exit %v is not the SIGKILL it was", err)
	}
}

func TestAnOOMKillDuringASigkilledRunIsAMemoryCeilingWithItsLimit(t *testing.T) {
	s := &Supervisor{memory: fakeMemory{before: memoryCounters{oomKills: 3}, after: memoryCounters{oomKills: 4, limit: 1 << 30, bounded: true}}}
	var ceiling *MemoryCeilingError
	if err := s.runWatched(shell(t, "kill -9 $$")); !errors.As(err, &ceiling) {
		t.Fatalf("a SIGKILL with oom_kill counted up is %v, want a memory ceiling", err)
	}
	if !ceiling.Bounded || ceiling.Limit != 1<<30 {
		t.Fatalf("the ceiling is %+v, want the cgroup limit of 1 GiB", ceiling)
	}
}

func TestAnOOMKillWithoutASigkillIsNotAMemoryCeiling(t *testing.T) {
	s := &Supervisor{memory: fakeMemory{before: memoryCounters{oomKills: 3}, after: memoryCounters{oomKills: 4}}}
	var ceiling *MemoryCeilingError
	if err := s.runWatched(shell(t, "exit 1")); errors.As(err, &ceiling) || err == nil {
		t.Fatalf("a failing exit with oom_kill counted up is %v, want an ordinary failure", err)
	}
}

func TestAnExitStatus137IsNotASigkill(t *testing.T) {
	if err := shell(t, "exit 137").Run(); killedBySIGKILL(err) {
		t.Fatalf("exit status 137 read as a SIGKILL: %v", err)
	}
}

func TestAnUnwatchedSigkillIsAnOrdinaryExit(t *testing.T) {
	s := &Supervisor{memory: absentMemory{}}
	var ceiling *MemoryCeilingError
	if err := s.runWatched(shell(t, "kill -9 $$")); errors.As(err, &ceiling) {
		t.Fatalf("a bridge with no cgroup to read became a memory ceiling: %v", err)
	}
}

type vanishingMemory struct {
	before memoryCounters
}

func (f vanishingMemory) watch(int) (func() (memoryCounters, bool), bool) {
	reads := 0
	return func() (memoryCounters, bool) {
		reads++
		if reads == 1 {
			return f.before, true
		}
		return memoryCounters{oomKills: 9, limit: 1, bounded: true}, false
	}, true
}

func TestASessionOnAnotherHostIsNeverAMemoryCeiling(t *testing.T) {
	s := &Supervisor{memory: fakeMemory{before: memoryCounters{oomKills: 3}, after: memoryCounters{oomKills: 4, limit: 1 << 30, bounded: true}}}
	var ceiling *MemoryCeilingError
	err := s.runCommand(shell(t, "kill -9 $$"), state.Session{Name: "remote", Host: "far"})
	if errors.As(err, &ceiling) {
		t.Fatalf("a remote bridge became a memory ceiling from the local cgroup: %v", err)
	}
	if !killedBySIGKILL(err) {
		t.Fatalf("the remote exit %v is not the SIGKILL it was", err)
	}
}

func TestALocalSessionWithAnOOMKillIsAMemoryCeiling(t *testing.T) {
	s := &Supervisor{memory: fakeMemory{before: memoryCounters{oomKills: 3}, after: memoryCounters{oomKills: 4, limit: 1 << 30, bounded: true}}}
	var ceiling *MemoryCeilingError
	if err := s.runCommand(shell(t, "kill -9 $$"), state.Session{Name: "local"}); !errors.As(err, &ceiling) {
		t.Fatalf("a local SIGKILL with oom_kill counted up is %v, want a memory ceiling", err)
	}
}

func TestAVanishedCgroupEventsIsAnOrdinaryExit(t *testing.T) {
	s := &Supervisor{memory: vanishingMemory{before: memoryCounters{oomKills: 3}}}
	var ceiling *MemoryCeilingError
	if err := s.runWatched(shell(t, "kill -9 $$")); errors.As(err, &ceiling) {
		t.Fatalf("a cgroup whose memory.events vanished at the exit became a memory ceiling: %v", err)
	}
}

func TestAnOOMKillInAnUnboundedCgroupIsAMemoryCeilingWithoutALimit(t *testing.T) {
	s := &Supervisor{memory: fakeMemory{before: memoryCounters{oomKills: 3}, after: memoryCounters{oomKills: 4}}}
	var ceiling *MemoryCeilingError
	if err := s.runWatched(shell(t, "kill -9 $$")); !errors.As(err, &ceiling) {
		t.Fatalf("a SIGKILL with oom_kill counted up in an unbounded cgroup is %v, want a memory ceiling", err)
	}
	if ceiling.Bounded {
		t.Fatalf("the ceiling names a limit %+v, but the cgroup has no finite memory.max", ceiling)
	}
}
