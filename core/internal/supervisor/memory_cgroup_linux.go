package supervisor

import (
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	cgroupRoot   = "/sys/fs/cgroup"
	procRoot     = "/proc"
	oomKillField = "oom_kill"
	unlimited    = "max"
)

type cgroupMemory struct {
	root string
	proc string
}

func defaultMemoryWatch() memoryWatch {
	return cgroupMemory{root: cgroupRoot, proc: procRoot}
}

func (c cgroupMemory) watch(pid int) (func() (memoryCounters, bool), bool) {
	dir, ok := c.cgroupDir(pid)
	if !ok {
		return nil, false
	}
	return func() (memoryCounters, bool) {
		return readMemoryCounters(dir)
	}, true
}

func (c cgroupMemory) cgroupDir(pid int) (string, bool) {
	raw, err := os.ReadFile(filepath.Join(c.proc, strconv.Itoa(pid), "cgroup"))
	if err != nil {
		return "", false
	}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if path, ok := strings.CutPrefix(line, "0::"); ok {
			return filepath.Join(c.root, path), true
		}
	}
	return "", false
}

func readMemoryCounters(dir string) (memoryCounters, bool) {
	unit := os.DirFS(dir)
	events, err := fs.ReadFile(unit, "memory.events")
	if err != nil {
		return memoryCounters{}, false
	}
	kills, ok := oomKills(string(events))
	if !ok {
		return memoryCounters{}, false
	}
	counters := memoryCounters{oomKills: kills}
	if raw, err := fs.ReadFile(unit, "memory.max"); err == nil {
		counters.limit, counters.bounded = parseLimit(strings.TrimSpace(string(raw)))
	}
	return counters, true
}

func oomKills(events string) (uint64, bool) {
	for _, line := range strings.Split(events, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[0] == oomKillField {
			kills, err := strconv.ParseUint(fields[1], 10, 64)
			return kills, err == nil
		}
	}
	return 0, false
}

func parseLimit(raw string) (uint64, bool) {
	if raw == unlimited {
		return 0, false
	}
	limit, err := strconv.ParseUint(raw, 10, 64)
	return limit, err == nil
}
