package fleet

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/runner"
)

func TestUsedMemoryIsTotalMinusAvailable(t *testing.T) {
	available := uint64(3 << 30)
	used := usedMemory(runner.Resources{MemoryBytes: 8 << 30, AvailableBytes: &available})
	if used == nil || *used != 5<<30 {
		t.Fatalf("used memory = %v, want 5 GiB", used)
	}
}

func TestUsedMemoryIsAbsentWhenTheAvailableFigureIsUnknownOrImpossible(t *testing.T) {
	impossible := uint64(9 << 30)
	for name, resources := range map[string]runner.Resources{
		"unknown":    {MemoryBytes: 8 << 30},
		"impossible": {MemoryBytes: 8 << 30, AvailableBytes: &impossible},
	} {
		if used := usedMemory(resources); used != nil {
			t.Errorf("%s: used memory must be absent, got %d", name, *used)
		}
	}
}
