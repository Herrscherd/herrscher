//go:build linux

package supervisor

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func cgroupFixture(t *testing.T, pid int, events, limit string) cgroupMemory {
	t.Helper()
	root := t.TempDir()
	proc := filepath.Join(root, "proc")
	unit := filepath.Join(root, "sys", "unit.scope")
	for _, dir := range []string{filepath.Join(proc, strconv.Itoa(pid)), unit} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, content string) {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(proc, strconv.Itoa(pid), "cgroup"), "0::/unit.scope\n")
	write(filepath.Join(unit, "memory.events"), events)
	write(filepath.Join(unit, "memory.max"), limit+"\n")
	return cgroupMemory{root: filepath.Join(root, "sys"), proc: proc}
}

func TestTheCgroupCountsTheOOMKillsAndItsLimit(t *testing.T) {
	watch := cgroupFixture(t, 42, "low 0\nhigh 0\noom 1\noom_kill 2\n", "1073741824")
	read, ok := watch.watch(42)
	if !ok {
		t.Fatal("the cgroup of a live process is not found")
	}
	got, ok := read()
	if !ok || got.oomKills != 2 || !got.bounded || got.limit != 1<<30 {
		t.Fatalf("read %+v, %v, want two OOM kills under a 1 GiB limit", got, ok)
	}
}

func TestAnUnlimitedCgroupHasNoLimit(t *testing.T) {
	watch := cgroupFixture(t, 43, "oom_kill 0\n", "max")
	read, ok := watch.watch(43)
	if !ok {
		t.Fatal("the cgroup of a live process is not found")
	}
	if got, ok := read(); !ok || got.bounded {
		t.Fatalf("read %+v, %v, want no limit", got, ok)
	}
}

func TestAProcessWithoutACgroupIsNotWatched(t *testing.T) {
	watch := cgroupFixture(t, 44, "oom_kill 0\n", "max")
	if _, ok := watch.watch(99); ok {
		t.Fatal("a pid with no cgroup file is watched")
	}
}
