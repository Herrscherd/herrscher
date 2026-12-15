package host

import (
	"context"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const fakeResourcesOutput = "cpus 4\nmemory_kb 8388608\n"

type resourcesRunner struct{}

func (resourcesRunner) Command(ctx context.Context, _ string, argv ...string) *exec.Cmd {
	if slices.Equal(argv, runner.ResourcesArgv()) {
		return exec.CommandContext(ctx, "printf", "%s", fakeResourcesOutput)
	}
	return exec.CommandContext(ctx, "false")
}

func (resourcesRunner) Copy(ctx context.Context, _, _ string) *exec.Cmd {
	return exec.CommandContext(ctx, "false")
}

func (resourcesRunner) Describe() string { return "fake" }

func TestProbeRecordsTheCPUAndRAMOfAReachableHost(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddHost(state.Host{AllProjects: true, Name: "build1", SSH: "me@build1"}); err != nil {
		t.Fatal(err)
	}
	host, _ := st.FindHost("build1")
	probe := probeHost(t.Context(), newHostMessages(), clitext.NewMessages(), testLanguage()(), host, resourcesRunner{}, 0)
	if _, err := st.UpdateHost("build1", probe.apply); err != nil {
		t.Fatal(err)
	}
	got, _ := st.FindHost("build1")
	if got.Cores != 4 || got.MemoryBytes != 8<<30 || got.ResourcesAt == nil {
		t.Fatalf("the probe must record 4 CPUs and 8 GiB, got cores %d memory %d at %v", got.Cores, got.MemoryBytes, got.ResourcesAt)
	}
}

func TestHostListShowsTheCPUAndRAMOfAHost(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddHost(state.Host{AllProjects: true, Name: "build1", SSH: "me@build1", Cores: 4, MemoryBytes: 8 << 30}); err != nil {
		t.Fatal(err)
	}
	listed, err := listHosts(clitext.NewMessages(), testLanguage()(), st, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(listed, "4 CPU, 8.0 GiB RAM") {
		t.Fatalf("host list must show the CPU and RAM:\n%s", listed)
	}
}

func TestHostListSaysWhenTheCPUAndRAMWereNeverMeasured(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddHost(state.Host{AllProjects: true, Name: "build1", SSH: "me@build1"}); err != nil {
		t.Fatal(err)
	}
	listed, err := listHosts(clitext.NewMessages(), testLanguage()(), st, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(listed, "CPU and RAM not measured") {
		t.Fatalf("host list must say the CPU and RAM are unknown:\n%s", listed)
	}
}

func TestHostListJSONCarriesTheCPUAndRAMOfAHost(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddHost(state.Host{AllProjects: true, Name: "build1", SSH: "me@build1", Cores: 4, MemoryBytes: 8 << 30}); err != nil {
		t.Fatal(err)
	}
	listed, err := listHosts(clitext.NewMessages(), testLanguage()(), st, true)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(listed, `"cores":4`) || !strings.Contains(listed, `"memorybytes":8589934592`) {
		t.Fatalf("host list JSON must carry cores and memorybytes:\n%s", listed)
	}
}

func TestHostCheckReportNamesTheCPUAndRAM(t *testing.T) {
	report := formatHostReport(clitext.NewMessages(), testLanguage()(), hostReport{Host: "build1", SSH: "me@build1", Cores: 2, MemoryBytes: 4 << 30})
	if !strings.Contains(report, "- hardware: 2 CPU, 4.0 GiB RAM") {
		t.Fatalf("host check report must name the hardware:\n%s", report)
	}
}

type unreadableResourcesRunner struct {
	resourcesRunner
}

func (unreadableResourcesRunner) Command(ctx context.Context, _ string, argv ...string) *exec.Cmd {
	if slices.Equal(argv, runner.ResourcesArgv()) {
		return exec.CommandContext(ctx, "printf", "%s", "no figures here")
	}
	return exec.CommandContext(ctx, "false")
}

func TestProbeWarnsWhenTheCPUAndRAMCannotBeRead(t *testing.T) {
	host := state.Host{AllProjects: true, Name: "build1", SSH: "me@build1"}
	probe := probeHost(t.Context(), newHostMessages(), clitext.NewMessages(), testLanguage()(), host, unreadableResourcesRunner{}, 0)
	notes := strings.Join(probe.notes, "\n")
	if !strings.Contains(notes, "the CPU and RAM could not be read") {
		t.Fatalf("host check must warn that the CPU and RAM were not read:\n%s", notes)
	}
}

const fakeAvailableResourcesOutput = "cpus 4\nmemory_kb 8388608\nmemory_available_kb 4194304\n"

type availableResourcesRunner struct {
	resourcesRunner
}

func (availableResourcesRunner) Command(ctx context.Context, _ string, argv ...string) *exec.Cmd {
	if slices.Equal(argv, runner.ResourcesArgv()) {
		return exec.CommandContext(ctx, "printf", "%s", fakeAvailableResourcesOutput)
	}
	return exec.CommandContext(ctx, "false")
}

func TestProbeRecordsTheMemoryInUseOfAReachableHost(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddHost(state.Host{AllProjects: true, Name: "build1", SSH: "me@build1"}); err != nil {
		t.Fatal(err)
	}
	host, _ := st.FindHost("build1")
	probe := probeHost(t.Context(), newHostMessages(), clitext.NewMessages(), testLanguage()(), host, availableResourcesRunner{}, 0)
	if _, err := st.UpdateHost("build1", probe.apply); err != nil {
		t.Fatal(err)
	}
	got, _ := st.FindHost("build1")
	if got.MemoryUsedBytes == nil || *got.MemoryUsedBytes != 4<<30 {
		t.Fatalf("the probe must record 4 GiB in use, got %v", got.MemoryUsedBytes)
	}
}

func TestProbeRecordsAReachableHostAsReachable(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddHost(state.Host{AllProjects: true, Name: "build1", SSH: "me@build1"}); err != nil {
		t.Fatal(err)
	}
	host, _ := st.FindHost("build1")
	probe := probeHost(t.Context(), newHostMessages(), clitext.NewMessages(), testLanguage()(), host, resourcesRunner{}, 0)
	if _, err := st.UpdateHost("build1", probe.apply); err != nil {
		t.Fatal(err)
	}
	got, _ := st.FindHost("build1")
	if got.Reachable == nil || !*got.Reachable || got.ReachableAt == nil {
		t.Fatalf("the probe must record the host as reachable and when, got %v at %v", got.Reachable, got.ReachableAt)
	}
}

func TestProbeRecordsAnUnreachableHostAsUnreachable(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddHost(state.Host{AllProjects: true, Name: "build1", SSH: "me@build1"}); err != nil {
		t.Fatal(err)
	}
	host, _ := st.FindHost("build1")
	probe := probeHost(t.Context(), newHostMessages(), clitext.NewMessages(), testLanguage()(), host, nil, 0)
	if _, err := st.UpdateHost("build1", probe.apply); err != nil {
		t.Fatal(err)
	}
	got, _ := st.FindHost("build1")
	if got.Reachable == nil || *got.Reachable || got.ReachableAt == nil {
		t.Fatalf("the probe must record the host as unreachable and when, got %v at %v", got.Reachable, got.ReachableAt)
	}
}
