package manager

import (
	"context"
	"errors"
	"io"
	"slices"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type recordingMCPHosts struct {
	*fakeHosts

	st      *state.State
	pending [][]string
}

func (r *recordingMCPHosts) MaterializeMCP(ctx context.Context, name string, selection agent.MCPSelection, worktreePath string) error {
	r.pending = append(r.pending, r.st.MCPPendingSessions())
	return r.fakeHosts.MaterializeMCP(ctx, name, selection, worktreePath)
}

type alwaysFailMCPHosts struct {
	*fakeHosts
}

func (alwaysFailMCPHosts) MaterializeMCP(context.Context, string, agent.MCPSelection, string) error {
	return io.ErrUnexpectedEOF
}

func TestChangeMCPUseRecordsItsSessionsBeforeRegenerating(t *testing.T) {
	h, st := refreshHandler(t)
	hosts := &recordingMCPHosts{fakeHosts: &fakeHosts{name: "far"}, st: st}
	h.SetHosts(hosts)
	addRefreshSession(t, st, state.Session{Name: "s1", Host: "far", Worktree: t.TempDir()})
	if err := h.ChangeMCPUse(t.Context(), func() error { return st.SetMCPDefaultUse("alpha", true) }); err != nil {
		t.Fatal(err)
	}
	if len(hosts.pending) != 1 || !slices.Equal(hosts.pending[0], []string{"s1"}) {
		t.Fatalf("the record during the regeneration = %v, want s1 recorded before the files were written", hosts.pending)
	}
}

func TestChangeMCPUseClearsTheRecordOnceEverySessionRegenerates(t *testing.T) {
	h, st := refreshHandler(t)
	h.SetHosts(&fakeHosts{name: "far"})
	addRefreshSession(t, st, state.Session{Name: "s1", Host: "far", Worktree: t.TempDir()})
	if err := h.ChangeMCPUse(t.Context(), func() error { return st.SetMCPDefaultUse("alpha", true) }); err != nil {
		t.Fatal(err)
	}
	if got := st.MCPPendingSessions(); len(got) != 0 {
		t.Fatalf("pending sessions after a successful change = %v, want none", got)
	}
}

func TestChangeMCPUseKeepsTheRecordWhenTheRollbackFails(t *testing.T) {
	h, st := refreshHandler(t)
	h.SetHosts(alwaysFailMCPHosts{&fakeHosts{name: "far"}})
	addRefreshSession(t, st, state.Session{Name: "s1", Host: "far", Worktree: t.TempDir()})
	err := h.ChangeMCPUse(t.Context(), func() error { return st.SetMCPDefaultUse("alpha", true) })
	if _, ok := errors.AsType[*MCPRefreshError](err); !ok {
		t.Fatalf("ChangeMCPUse = %v, want the refresh failure reported", err)
	}
	if got := st.MCPPendingSessions(); !slices.Equal(got, []string{"s1"}) {
		t.Fatalf("pending sessions after a failed rollback = %v, want s1 kept for the operator", got)
	}
}

func TestMCPOperationGivesUpAtItsDeadlineWhileAnotherHoldsTheSlot(t *testing.T) {
	h, _ := refreshHandler(t)
	h.mcpBudget = 50 * time.Millisecond
	h.mcpSemaphore() <- struct{}{}
	called := false
	start := time.Now()
	err := h.ChangeMCPUse(t.Context(), func() error {
		called = true
		return nil
	})
	if !errors.Is(err, ErrMCPBusy) {
		t.Fatalf("ChangeMCPUse = %v, want ErrMCPBusy", err)
	}
	if called {
		t.Fatal("the change ran while another MCP operation held the slot")
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("the wait for the slot lasted %s, want it bounded by the 50ms budget", elapsed)
	}
}
