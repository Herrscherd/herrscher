package provision_test

import (
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/agent/provision"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/foldertest"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestRefreshWritesTheProviderFilesOfAnAgentSession(t *testing.T) {
	bench := newBench(t, "")
	wt := t.TempDir()
	bench.add(t, state.Session{Name: "s1", Agent: "roblox", Worktree: wt})
	if err := bench.desk().Refresh(t.Context(), "s1"); err != nil {
		t.Fatal(err)
	}
	if got := foldertest.ServerNames(t, wt); !slices.Equal(got, []string{"alpha", "beta"}) {
		t.Fatalf("agent session .mcp.json holds %v, want alpha and beta", got)
	}
}

func TestRefreshOfAnUnknownSessionFails(t *testing.T) {
	bench := newBench(t, "")
	if _, ok := errors.AsType[*roster.NotFoundError](bench.desk().Refresh(t.Context(), "ghost")); !ok {
		t.Fatal("Refresh of an unknown session must report roster.NotFoundError")
	}
}

func TestRefreshWithoutWorktreeWritesNothing(t *testing.T) {
	bench := newBench(t, "")
	dir := t.TempDir()
	t.Chdir(dir)
	bench.add(t, state.Session{Name: "s1", Agent: "roblox"})
	if err := bench.desk().Refresh(t.Context(), "s1"); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("a session without worktree wrote %d entries in the working directory", len(entries))
	}
}

func TestChangeMCPUseRegeneratesTheSessionsWhoseServersChange(t *testing.T) {
	bench := newBench(t, "")
	wt := t.TempDir()
	bench.add(t, state.Session{Name: "s1", Agent: "roblox", Worktree: wt})
	if err := bench.desk().Refresh(t.Context(), "s1"); err != nil {
		t.Fatal(err)
	}
	err := bench.desk().ChangeMCPUse(t.Context(), func() error { return bench.store.SetMCPAgentUse("roblox", "alpha", false) })
	if err != nil {
		t.Fatal(err)
	}
	if got := foldertest.ServerNames(t, wt); !slices.Equal(got, []string{"beta"}) {
		t.Fatalf("after the change .mcp.json holds %v, want beta only", got)
	}
}

func TestChangeMCPUseRevertsWhenARegenerationFails(t *testing.T) {
	bench := newBench(t, "")
	bench.add(t, state.Session{Name: "s1", Agent: "ghost", Worktree: t.TempDir()})
	err := bench.desk().ChangeMCPUse(t.Context(), func() error { return bench.store.SetMCPAgentUse("ghost", "alpha", true) })
	refresh, ok := errors.AsType[*provision.RefreshError](err)
	if !ok {
		t.Fatalf("ChangeMCPUse = %v, want a RefreshError", err)
	}
	if refresh.Session != "s1" {
		t.Fatalf("refresh error names %q, want s1", refresh.Session)
	}
	agentUses, _ := bench.store.MCPUseSnapshot()
	if _, declared := agentUses["ghost"]; declared {
		t.Fatalf("agent sets = %v, want the ghost agent back without a declared set", agentUses)
	}
}

func TestChangeMCPUseGivesBackTheDefaultSetAsItWas(t *testing.T) {
	bench := newBench(t, "")
	bench.needs.Hosts = &farHosts{failOnce: io.ErrUnexpectedEOF}
	if err := bench.store.SetMCPDefaultUse("beta", true); err != nil {
		t.Fatal(err)
	}
	bench.add(t, state.Session{Name: "s1", Host: "far", Worktree: t.TempDir()})
	err := bench.desk().ChangeMCPUse(t.Context(), func() error { return bench.store.SetMCPDefaultUse("alpha", true) })
	if _, ok := errors.AsType[*provision.RefreshError](err); !ok {
		t.Fatalf("ChangeMCPUse = %v, want the refresh failure reported", err)
	}
	if _, defaults := bench.store.MCPUseSnapshot(); !slices.Equal(defaults, []string{"beta"}) {
		t.Fatalf("default set = %v, want beta as it was before the change", defaults)
	}
}

func TestChangeMCPUseGivesBackTheSessionCutAsItWas(t *testing.T) {
	bench := newBench(t, "")
	bench.needs.Hosts = &farHosts{failOnce: io.ErrUnexpectedEOF}
	if err := bench.store.SetMCPDefaultUse("alpha", true); err != nil {
		t.Fatal(err)
	}
	if err := bench.store.SetMCPDefaultUse("beta", true); err != nil {
		t.Fatal(err)
	}
	bench.add(t, state.Session{Name: "s1", Host: "far", Worktree: t.TempDir()})
	if err := bench.store.SetSessionMCPCut("s1", "beta", true); err != nil {
		t.Fatal(err)
	}
	err := bench.desk().ChangeMCPUse(t.Context(), func() error { return bench.store.SetSessionMCPCut("s1", "alpha", true) })
	if _, ok := errors.AsType[*provision.RefreshError](err); !ok {
		t.Fatalf("ChangeMCPUse = %v, want the refresh failure reported", err)
	}
	sess, found := bench.store.FindSession("s1")
	if !found || !slices.Equal(sess.MCPOff, []string{"beta"}) {
		t.Fatalf("session cut = %v, want beta as it was before the change", sess.MCPOff)
	}
}

func TestChangeMCPUseRegeneratesAgainAfterTheRevert(t *testing.T) {
	bench := newBench(t, "")
	hosts := &farHosts{failOnce: io.ErrUnexpectedEOF}
	bench.needs.Hosts = hosts
	if err := bench.store.SetMCPDefaultUse("alpha", true); err != nil {
		t.Fatal(err)
	}
	bench.add(t, state.Session{Name: "s1", Host: "far", Worktree: t.TempDir()})
	err := bench.desk().ChangeMCPUse(t.Context(), func() error { return bench.store.SetMCPDefaultUse("alpha", false) })
	if _, ok := errors.AsType[*provision.RefreshError](err); !ok {
		t.Fatalf("ChangeMCPUse = %v, want the refresh failure reported", err)
	}
	if hosts.attempts != 2 {
		t.Fatalf("regeneration attempts = %d, want one before the revert and one after it", hosts.attempts)
	}
}

type trackedHosts struct {
	*farHosts

	track    sync.Mutex
	inFlight int
	peak     int
}

func (t *trackedHosts) MaterializeMCP(ctx context.Context, name, kind string, selection agent.MCPSelection, worktreePath string) error {
	t.enter()
	defer t.leave()
	time.Sleep(10 * time.Millisecond)
	return t.farHosts.MaterializeMCP(ctx, name, kind, selection, worktreePath)
}

func (t *trackedHosts) enter() {
	t.track.Lock()
	defer t.track.Unlock()
	t.inFlight++
	t.peak = max(t.peak, t.inFlight)
}

func (t *trackedHosts) leave() {
	t.track.Lock()
	defer t.track.Unlock()
	t.inFlight--
}

func TestMCPRegenerationsOfOneDeskRunOneAtATime(t *testing.T) {
	bench := newBench(t, "")
	hosts := &trackedHosts{farHosts: &farHosts{}}
	bench.needs.Hosts = hosts
	bench.add(t, state.Session{Name: "s1", Host: "far", Worktree: t.TempDir()})
	bench.add(t, state.Session{Name: "s2", Host: "far", Worktree: t.TempDir()})
	desk := bench.desk()
	var refreshErr, changeErr error
	var group sync.WaitGroup
	group.Add(2)
	go func() {
		defer group.Done()
		refreshErr = desk.Refresh(t.Context(), "s1")
	}()
	go func() {
		defer group.Done()
		changeErr = desk.ChangeMCPUse(t.Context(), func() error { return bench.store.SetMCPDefaultUse("alpha", true) })
	}()
	group.Wait()
	if refreshErr != nil || changeErr != nil {
		t.Fatalf("Refresh = %v, ChangeMCPUse = %v, want both to succeed", refreshErr, changeErr)
	}
	if hosts.peak != 1 {
		t.Fatalf("peak of concurrent MCP writes = %d, want 1", hosts.peak)
	}
}

func TestRefreshKeepsTheNoticeOfTheServersLeftOutInTheLanguageOfTheSession(t *testing.T) {
	bench := newBench(t, `{"worker": ["alpha"]}`)
	folder := t.TempDir()
	bench.add(t, state.Session{Name: "lead"})
	bench.add(t, state.Session{Name: "child", Parent: "lead", Agent: "roblox", Vendor: "banyan", Language: "fr", Worktree: folder})
	if err := bench.desk().Refresh(t.Context(), "child"); err != nil {
		t.Fatal(err)
	}
	if persona := foldertest.Read(t, folder).Persona; !strings.Contains(persona, "écarte beta") {
		t.Fatalf("persona = %q, want the notice of the dropped server in the session's language", persona)
	}
}

func TestChangeMCPLoadingWritesTheAlwaysLoadIntoTheSessionFile(t *testing.T) {
	bench := newBench(t, "")
	wt := t.TempDir()
	bench.add(t, state.Session{Name: "s1", Agent: "roblox", Worktree: wt})
	if err := bench.desk().Refresh(t.Context(), "s1"); err != nil {
		t.Fatal(err)
	}
	err := bench.desk().ChangeMCPUse(t.Context(), func() error { return bench.store.SetMCPAlwaysLoad("alpha", true) })
	if err != nil {
		t.Fatal(err)
	}
	written := foldertest.Read(t, wt)
	if got := alwaysLoadedIn(written, "alpha"); !got {
		t.Fatal("alpha is not written as always loaded after the change")
	}
	if got := alwaysLoadedIn(written, "beta"); got {
		t.Fatal("beta is written as always loaded though only alpha was set")
	}
}

func TestChangeMCPLoadingLeavesTheSessionsThatDoNotKeepTheServerAlone(t *testing.T) {
	bench := newBench(t, "")
	hosts := &farHosts{}
	bench.needs.Hosts = hosts
	if err := bench.store.SetMCPDefaultUse("beta", true); err != nil {
		t.Fatal(err)
	}
	bench.add(t, state.Session{Name: "s1", Host: "far", Worktree: t.TempDir()})
	err := bench.desk().ChangeMCPUse(t.Context(), func() error { return bench.store.SetMCPAlwaysLoad("alpha", true) })
	if err != nil {
		t.Fatal(err)
	}
	if hosts.attempts != 0 {
		t.Fatalf("regenerations = %d, want none for a session that keeps only beta", hosts.attempts)
	}
}

func TestChangeMCPLoadingGivesBackTheLoadingAsItWas(t *testing.T) {
	bench := newBench(t, "")
	bench.needs.Hosts = &farHosts{failOnce: io.ErrUnexpectedEOF}
	if err := bench.store.SetMCPDefaultUse("alpha", true); err != nil {
		t.Fatal(err)
	}
	bench.add(t, state.Session{Name: "s1", Host: "far", Worktree: t.TempDir()})
	err := bench.desk().ChangeMCPUse(t.Context(), func() error { return bench.store.SetMCPAlwaysLoad("alpha", true) })
	if _, ok := errors.AsType[*provision.RefreshError](err); !ok {
		t.Fatalf("ChangeMCPUse = %v, want the refresh failure reported", err)
	}
	if got := bench.store.MCPAlwaysLoaded(); len(got) != 0 {
		t.Fatalf("always loaded after the failed change = %v, want none", got)
	}
}

func alwaysLoadedIn(written backendfixture.Workspace, name string) bool {
	for idx := range written.Servers {
		if written.Servers[idx].Name == name {
			return written.Servers[idx].AlwaysLoad
		}
	}
	return false
}
