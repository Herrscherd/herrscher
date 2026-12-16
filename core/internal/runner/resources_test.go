package runner

import (
	"errors"
	"testing"
)

func TestParseResourcesReadsLinuxOutput(t *testing.T) {
	got, err := ParseResources("cpus 8\nmemory_kb 16384\n")
	if err != nil {
		t.Fatal(err)
	}
	if got.CPUs != 8 || got.MemoryBytes != 16384*1024 {
		t.Fatalf("ParseResources = %+v, want 8 CPUs and 16 MiB", got)
	}
}

func TestParseResourcesReadsMacOSOutput(t *testing.T) {
	got, err := ParseResources("cpus 10\nmemory_bytes 34359738368\n")
	if err != nil {
		t.Fatal(err)
	}
	if got.CPUs != 10 || got.MemoryBytes != 34359738368 {
		t.Fatalf("ParseResources = %+v, want 10 CPUs and 32 GiB", got)
	}
}

func TestParseResourcesRefusesAFigureOutOfRange(t *testing.T) {
	for _, out := range []string{
		"cpus -4\nmemory_kb 16384\n",
		"cpus 0\nmemory_kb 16384\n",
		"cpus 99999999999999999999999\nmemory_kb 16384\n",
		"cpus 8\nmemory_kb -1\n",
		"cpus 8\nmemory_kb 18014398509481984\n",
		"cpus 8\nmemory_kb 18446744073709551615\n",
	} {
		if _, err := ParseResources(out); !errors.Is(err, ErrResourcesUnreadable) {
			t.Fatalf("ParseResources(%q) error = %v, want ErrResourcesUnreadable", out, err)
		}
	}
}

func TestParseResourcesAcceptsTheLargestMemoryInKiB(t *testing.T) {
	got, err := ParseResources("cpus 8\nmemory_kb 18014398509481983\n")
	if err != nil {
		t.Fatal(err)
	}
	if got.MemoryBytes != 18014398509481983*1024 {
		t.Fatalf("ParseResources memory = %d, want the largest KiB figure in bytes", got.MemoryBytes)
	}
}

func TestParseResourcesRefusesAnOutputMissingAFigure(t *testing.T) {
	for _, out := range []string{"", "cpus 8\n", "memory_kb 16384\n", "cpus \nmemory_kb 16384\n", "cpus 0\nmemory_kb 16384\n"} {
		if _, err := ParseResources(out); !errors.Is(err, ErrResourcesUnreadable) {
			t.Fatalf("ParseResources(%q) error = %v, want ErrResourcesUnreadable", out, err)
		}
	}
}

func TestParseResourcesReadsTheAvailableMemory(t *testing.T) {
	got, err := ParseResources("cpus 4\nmemory_kb 8388608\nmemory_available_kb 4194304\n")
	if err != nil {
		t.Fatal(err)
	}
	if got.AvailableBytes == nil || *got.AvailableBytes != 4<<30 {
		t.Fatalf("ParseResources = %+v, want 4 GiB available", got)
	}
}

func TestParseResourcesLeavesTheAvailableMemoryUnknownWhenAbsent(t *testing.T) {
	got, err := ParseResources("cpus 4\nmemory_kb 8388608\n")
	if err != nil {
		t.Fatal(err)
	}
	if got.AvailableBytes != nil {
		t.Fatalf("ParseResources = %+v, want no available memory", got)
	}
}
