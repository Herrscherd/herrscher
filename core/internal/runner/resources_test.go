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

func TestParseResourcesRefusesAnOutputMissingAFigure(t *testing.T) {
	for _, out := range []string{"", "cpus 8\n", "memory_kb 16384\n", "cpus \nmemory_kb 16384\n", "cpus 0\nmemory_kb 16384\n"} {
		if _, err := ParseResources(out); !errors.Is(err, ErrResourcesUnreadable) {
			t.Fatalf("ParseResources(%q) error = %v, want ErrResourcesUnreadable", out, err)
		}
	}
}
