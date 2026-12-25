package fleet_test

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func provisionedHost() fleet.Host {
	return fleet.Host{AllProjects: true, Name: hostName, Workspace: hostWorkspace, Bin: hostBin, Version: sourceRevision}
}

func sshHost() fleet.Host {
	return fleet.Host{AllProjects: true, Name: hostName, SSH: hostTarget, HostKey: pinnedKey}
}

func check(t *testing.T, host fleet.Host, connect fleet.Connector, rounds fleet.Rounds) (fleet.Report, fleet.Host) {
	t.Helper()
	store := newStore(t, host)
	return checkIn(t, store, connect, rounds)
}

func checkIn(t *testing.T, store *state.State, connect fleet.Connector, rounds fleet.Rounds) (fleet.Report, fleet.Host) {
	t.Helper()
	started := time.Now()
	report, err := deskOn(store, connect, withSource, rounds).Check(t.Context(), hostName)
	if err != nil {
		t.Fatalf("the check answered %v, want a report", err)
	}
	if spent := time.Since(started); spent >= wideRound {
		t.Fatalf("the check ran %v, want each stage stopped by its round", spent)
	}
	return report, registered(t, store)
}

func findingKeys(report fleet.Report) []clitext.Key {
	keys := make([]clitext.Key, 0, len(report.Findings))
	for index := range report.Findings {
		keys = append(keys, report.Findings[index].Key)
	}
	return keys
}

func requireFindings(t *testing.T, report fleet.Report, want ...clitext.Key) {
	t.Helper()
	if got := findingKeys(report); !slices.Equal(got, want) {
		t.Fatalf("findings = %q, want %q", got, want)
	}
}

func requireFlag(t *testing.T, item string, got, want *bool) {
	t.Helper()
	switch {
	case got == nil && want == nil:
	case got == nil || want == nil || *got != *want:
		t.Fatalf("%s = %v, want %v", item, got, want)
	}
}

func TestCheckOnAHostThatAnswersReportsEachPoint(t *testing.T) {
	report, _ := check(t, provisionedHost(), line{run: measuring(fullResources)}, wideRounds())
	if !report.Reachable || report.Herrscher != sourceRevision || report.Drift {
		t.Fatalf("report = %+v", report)
	}
	requireFlag(t, "workspace", report.Workspace, new(true))
	requireFlag(t, "git", report.Git, new(true))
	requireFindings(t, report)
	if report.Load == nil || *report.Load != 1.5 {
		t.Fatalf("load = %v, want the one the host printed", report.Load)
	}
}

func TestCheckReportsVersionDrift(t *testing.T) {
	host := provisionedHost()
	host.Version = "old1234"
	report, _ := check(t, host, line{run: measuring(fullResources)}, wideRounds())
	if !report.Drift || report.Herrscher != "old1234" {
		t.Fatalf("report = %+v, want a drift from old1234", report)
	}
	requireFindings(t, report, clitext.HostCheckDrift)
}

func TestCheckSaysWhenNothingIsProvisioned(t *testing.T) {
	host := provisionedHost()
	host.Bin, host.Version = "", ""
	report, _ := check(t, host, line{run: measuring(fullResources)}, wideRounds())
	if report.Herrscher != "" {
		t.Fatalf("herrscher = %q, want none", report.Herrscher)
	}
	requireFindings(t, report, clitext.HostCheckNoProvision)
}

func TestCheckAsksAnUnreachableHostNothingMore(t *testing.T) {
	remote := &machine{reply: func(ctx context.Context, _ []string) *exec.Cmd { return refuses(ctx) }}
	report, host := check(t, provisionedHost(), line{run: scripted(remote.run)}, wideRounds())
	if report.Reachable || len(remote.steps) != 1 {
		t.Fatalf("reachable = %t after %d questions, want an unreachable host asked once", report.Reachable, len(remote.steps))
	}
	requireFlag(t, "workspace", report.Workspace, new(false))
	requireFlag(t, "git", report.Git, new(false))
	requireFlag(t, "recorded reachable", host.Reachable, new(false))
	if host.ReachableAt == nil {
		t.Fatal("the check must record when it saw the host unreachable")
	}
}

func TestCheckGivesUpReachingAtItsRound(t *testing.T) {
	rounds := wideRounds()
	rounds.Reach = stallRound
	report, host := check(t, provisionedHost(), line{run: onSteps(stalls, reachStep)}, rounds)
	requireFindings(t, report, clitext.HostFaultUnreachable)
	if !errors.Is(report.Findings[0].Cause, fleet.ErrTimedOut) {
		t.Fatalf("cause = %v, want fleet.ErrTimedOut", report.Findings[0].Cause)
	}
	if want := []fleet.Item{fleet.ItemHerrscher, fleet.ItemWorkspace, fleet.ItemGit}; !slices.Equal(report.Unknown, want) {
		t.Fatalf("unknown = %q, want %q", report.Unknown, want)
	}
	requireFlag(t, "workspace", report.Workspace, nil)
	requireFlag(t, "git", report.Git, nil)
	requireFlag(t, "recorded reachable", host.Reachable, new(false))
	requireNoMeasure(t, host)
}

func requireNoMeasure(t *testing.T, host fleet.Host) {
	t.Helper()
	if host.Load != nil || host.Cores != 0 || host.MemoryBytes != 0 || host.KeyChanged != "" {
		t.Fatalf("the check recorded measures it did not take: %+v", host)
	}
}

func TestCheckTellsAStepThatStalledFromAnAbsence(t *testing.T) {
	cases := map[string]struct {
		step    string
		item    fleet.Item
		finding clitext.Key
	}{
		"binary":    {step: hostBin, item: fleet.ItemHerrscher, finding: clitext.HostCheckUnanswered},
		"workspace": {step: "test", item: fleet.ItemWorkspace, finding: clitext.HostCheckWorkspaceTimeout},
		"git":       {step: "git", item: fleet.ItemGit, finding: clitext.HostCheckGitTimeout},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			rounds := wideRounds()
			rounds.Reach = time.Second
			report, _ := check(t, provisionedHost(), line{run: onSteps(stalls, tc.step)}, rounds)
			if !report.Reachable || !slices.Equal(report.Unknown, []fleet.Item{tc.item}) {
				t.Fatalf("reachable = %t, unknown = %q, want only %s unknown on a host that answers", report.Reachable, report.Unknown, tc.item)
			}
			if first := report.Findings[0]; first.Key != tc.finding || !errors.Is(first.Cause, fleet.ErrTimedOut) {
				t.Fatalf("finding = %+v, want %s timed out", first, tc.finding)
			}
		})
	}
}

func TestCheckReportsRefusedStepsAsAbsencesInOrder(t *testing.T) {
	remote := &allTogether{steps: 3, reached: make(chan struct{})}
	report, _ := check(t, provisionedHost(), line{run: scripted(remote.refuse)}, wideRounds())
	if keys := findingKeys(report)[:3]; !slices.Equal(keys, []clitext.Key{clitext.HostCheckUnanswered, clitext.HostCheckWorkspaceMissing, clitext.HostCheckGitMissing}) {
		t.Fatalf("findings = %q, want the binary, the workspace then git", keys)
	}
	if len(report.Unknown) != 0 {
		t.Fatalf("unknown = %q, want a refusal to be an answer", report.Unknown)
	}
	requireFlag(t, "workspace", report.Workspace, new(false))
	requireFlag(t, "git", report.Git, new(false))
}

type allTogether struct {
	mu      sync.Mutex
	arrived int
	steps   int
	reached chan struct{}
}

func (a *allTogether) refuse(ctx context.Context, argv []string) *exec.Cmd {
	if argv[0] == reachStep {
		return succeeds(ctx)
	}
	if !slices.Contains([]string{hostBin, "test", "git"}, argv[0]) {
		return refuses(ctx)
	}
	a.mu.Lock()
	a.arrived++
	if a.arrived == a.steps {
		close(a.reached)
	}
	a.mu.Unlock()
	select {
	case <-a.reached:
		return refuses(ctx)
	case <-ctx.Done():
		return stalls(ctx)
	}
}

func TestCheckStopsItsMeasuresAtTheirRound(t *testing.T) {
	rounds := wideRounds()
	rounds.Probe = stallRound
	host := sshHost()
	host.Workspace, host.Bin, host.Version = hostWorkspace, hostBin, sourceRevision
	report, after := check(t, host, line{run: onSteps(stalls, "sh"), scan: scanStalled}, rounds)
	requireFlag(t, "recorded reachable", after.Reachable, new(true))
	requireNoMeasure(t, after)
	requireFindings(t, report, clitext.HostFaultKeyUnreadable, clitext.HostResourcesUnreadable)
	if !errors.Is(report.Findings[0].Cause, fleet.ErrTimedOut) {
		t.Fatalf("cause = %v, want fleet.ErrTimedOut", report.Findings[0].Cause)
	}
	if after.HostKey != pinnedKey {
		t.Fatalf("pinned key = %q, want it untouched", after.HostKey)
	}
}

func TestCheckRecordsTheHardwareOfTheHost(t *testing.T) {
	_, host := check(t, provisionedHost(), line{run: measuring(fullResources)}, wideRounds())
	if host.Cores != 4 || host.MemoryBytes != 8<<30 || host.ResourcesAt == nil {
		t.Fatalf("recorded %d CPU and %d bytes at %v, want 4 CPU and 8 GiB", host.Cores, host.MemoryBytes, host.ResourcesAt)
	}
	if host.MemoryUsedBytes == nil || *host.MemoryUsedBytes != 4<<30 {
		t.Fatalf("memory in use = %v, want 4 GiB", host.MemoryUsedBytes)
	}
	requireFlag(t, "recorded reachable", host.Reachable, new(true))
}

func TestCheckLeavesAnImplausibleMemoryInUseUnknown(t *testing.T) {
	for name, resources := range map[string]string{
		"absent":      "cpus 4\nmemory_kb 8388608\n",
		"above total": "cpus 4\nmemory_kb 8388608\nmemory_available_kb 9437184\n",
	} {
		t.Run(name, func(t *testing.T) {
			_, host := check(t, provisionedHost(), line{run: measuring(resources)}, wideRounds())
			if host.MemoryUsedBytes != nil {
				t.Fatalf("memory in use = %d, want it unknown", *host.MemoryUsedBytes)
			}
		})
	}
}

func TestCheckWarnsWhenTheHardwareCannotBeRead(t *testing.T) {
	report, _ := check(t, provisionedHost(), line{run: measuring("no figures here")}, wideRounds())
	requireFindings(t, report, clitext.HostResourcesUnreadable)
}

func TestCheckKeepsTheLastMeasuresOfAHostThatStopped(t *testing.T) {
	store := newStore(t, provisionedHost())
	checkIn(t, store, line{run: measuring(fullResources)}, wideRounds())
	report, host := checkIn(t, store, line{run: onSteps(refuses, reachStep)}, wideRounds())
	if report.Load != nil {
		t.Fatalf("reported load = %v, want none read from a stopped host", *report.Load)
	}
	if host.Load == nil || *host.Load != 1.5 || host.Cores != 4 || host.MemoryUsedBytes == nil {
		t.Fatalf("a stopped host must keep its last measures, got %+v", host)
	}
}

func TestCheckBlocksAHostWhoseKeyChanged(t *testing.T) {
	report, host := check(t, sshHost(), line{run: measuring(fullResources), scan: presenting(otherKey)}, wideRounds())
	if !slices.Contains(findingKeys(report), clitext.HostKeyChangedNotice) {
		t.Fatalf("findings = %q, want the changed key", findingKeys(report))
	}
	if host.HostKey != pinnedKey || host.KeyChanged != otherKey {
		t.Fatalf("pinned %q, changed %q, want the pin kept and the new key recorded", host.HostKey, host.KeyChanged)
	}
}

func TestCheckNeverUnblocksAPinnedHost(t *testing.T) {
	unreadable := errors.New("no key learned")
	for name, scan := range map[string]func(context.Context) (runner.HostKey, error){
		"the pinned key again": presenting(pinnedKey),
		"no key learned":       scanRefused(unreadable),
		"the new key again":    presenting(otherKey),
	} {
		t.Run(name, func(t *testing.T) {
			blocked := sshHost()
			blocked.KeyChanged = otherKey
			_, host := check(t, blocked, line{run: measuring(fullResources), scan: scan}, wideRounds())
			if host.KeyChanged != otherKey {
				t.Fatalf("changed key = %q, want the block kept", host.KeyChanged)
			}
		})
	}
}

func TestCheckReportsABinaryThatIsNotTheOneInstalled(t *testing.T) {
	host := provisionedHost()
	host.BinSHA256 = otherDigest
	remote := func(ctx context.Context, argv []string) *exec.Cmd {
		if slices.Equal(argv, runner.BinaryDigestArgv(hostBin)) {
			return prints(ctx, builtDigest+"  "+hostBin+"\n")
		}
		return measuring(fullResources)(ctx, argv)
	}
	report, _ := check(t, host, line{run: scripted(remote)}, wideRounds())
	requireFindings(t, report, clitext.HostFaultBinaryChanged)
}

func TestCheckKeepsASettingEditedWhileItRan(t *testing.T) {
	store := newStore(t, provisionedHost())
	only, err := fleet.OnlyProjects([]string{"api"})
	if err != nil {
		t.Fatal(err)
	}
	var edit sync.Once
	remote := func(ctx context.Context, argv []string) *exec.Cmd {
		edit.Do(func() {
			if _, updateErr := store.UpdateHost(hostName, fleet.Change{Projects: &only}.Apply); updateErr != nil {
				t.Error(updateErr)
			}
		})
		return measuring(fullResources)(ctx, argv)
	}
	_, host := checkIn(t, store, line{run: scripted(remote)}, wideRounds())
	if !slices.Equal(host.Projects, []string{"api"}) || host.AllProjects || host.Load == nil {
		t.Fatalf("the check must record its measures and keep the edit, got %+v", host)
	}
}

func TestCheckWritesNothingOnAHostChangedMeanwhile(t *testing.T) {
	for name, recreate := range map[string]bool{"replaced": true, "removed": false} {
		t.Run(name, func(t *testing.T) {
			store := newStore(t, provisionedHost())
			fresh := fleet.Host{Name: hostName}
			var swap sync.Once
			remote := func(ctx context.Context, argv []string) *exec.Cmd {
				swap.Do(func() { swapHost(t, store, recreate, fresh) })
				return measuring(fullResources)(ctx, argv)
			}
			_, err := deskOn(store, line{run: scripted(remote)}, withSource, wideRounds()).Check(t.Context(), hostName)
			if !errors.Is(err, fleet.ErrReplaced) {
				t.Fatalf("the check answered %v, want fleet.ErrReplaced", err)
			}
			host, found := store.FindHost(hostName)
			if found != recreate {
				t.Fatalf("registered = %t, want %t", found, recreate)
			}
			if recreate && hostJSON(t, host) != hostJSON(t, fresh) {
				t.Fatalf("the check wrote on the host that took the name: %+v", host)
			}
		})
	}
}

func swapHost(t *testing.T, store *state.State, recreate bool, fresh fleet.Host) {
	t.Helper()
	if _, err := store.RemoveHost(hostName); err != nil {
		t.Error(err)
	}
	if !recreate {
		return
	}
	if err := store.AddHost(fresh); err != nil {
		t.Error(err)
	}
}

func hostJSON(t *testing.T, host fleet.Host) string {
	t.Helper()
	data, err := json.Marshal(host)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestCheckNamesAHostThatIsNotRegistered(t *testing.T) {
	_, err := deskOn(newStore(t), line{}, withSource, wideRounds()).Check(t.Context(), hostName)
	if missing, ok := errors.AsType[*fleet.NotFoundError](err); !ok || missing.Name != hostName {
		t.Fatalf("the check answered %v, want the missing host named", err)
	}
}
