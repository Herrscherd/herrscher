package manager

import (
	"context"
	"errors"
	"io"
	"slices"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type recordingMCPHosts struct {
	*fakeHosts

	st      *state.State
	pending [][]string
}

func (r *recordingMCPHosts) MaterializeMCP(ctx context.Context, name, kind string, selection agent.MCPSelection, worktreePath string) error {
	r.pending = append(r.pending, r.st.MCPPendingSessions())
	return r.fakeHosts.MaterializeMCP(ctx, name, kind, selection, worktreePath)
}

type alwaysFailMCPHosts struct {
	*fakeHosts
}

func (alwaysFailMCPHosts) MaterializeMCP(context.Context, string, string, agent.MCPSelection, string) error {
	return io.ErrUnexpectedEOF
}

func TestChangeMCPUseRecordsItsSessionsBeforeRegenerating(t *testing.T) {
	h, st := refreshHandler(t)
	hosts := &recordingMCPHosts{fakeHosts: &fakeHosts{name: "far"}, st: st}
	h.SetHosts(hosts)
	addRefreshSession(t, st, state.Session{Person: authz.LocalPersonID, Name: "s1", Host: "far", Worktree: t.TempDir()})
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
	addRefreshSession(t, st, state.Session{Person: authz.LocalPersonID, Name: "s1", Host: "far", Worktree: t.TempDir()})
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
	addRefreshSession(t, st, state.Session{Person: authz.LocalPersonID, Name: "s1", Host: "far", Worktree: t.TempDir()})
	err := h.ChangeMCPUse(t.Context(), func() error { return st.SetMCPDefaultUse("alpha", true) })
	if _, ok := errors.AsType[*MCPRefreshError](err); !ok {
		t.Fatalf("ChangeMCPUse = %v, want the refresh failure reported", err)
	}
	if got := st.MCPPendingSessions(); !slices.Equal(got, []string{"s1"}) {
		t.Fatalf("pending sessions after a failed rollback = %v, want s1 kept for the operator", got)
	}
}

func TestChangeMCPUseReportsARollbackThatCouldNotPutTheSetBack(t *testing.T) {
	h, st := refreshHandler(t)
	h.SetHosts(alwaysFailMCPHosts{&fakeHosts{name: "far"}})
	addRefreshSession(t, st, state.Session{Person: authz.LocalPersonID, Name: "s1", Host: "far", Worktree: t.TempDir()})
	err := h.ChangeMCPUse(t.Context(), func() error { return st.SetMCPDefaultUse("alpha", true) })
	rollback, ok := errors.AsType[*MCPRollbackError](err)
	if !ok {
		t.Fatalf("ChangeMCPUse = %v, want an MCPRollbackError when the rollback fails", err)
	}
	if rollback.Cause == nil || rollback.Rollback == nil {
		t.Fatalf("MCPRollbackError = %+v, want both the cause and the rollback failure", rollback)
	}
	if _, ok := errors.AsType[*MCPRefreshError](rollback.Cause); !ok {
		t.Fatalf("cause = %v, want the refresh failure that started the rollback", rollback.Cause)
	}
}

func TestMCPOperationGivesUpAtItsDeadlineWhileAnotherHoldsTheSlot(t *testing.T) {
	h, _ := refreshHandler(t)
	h.mcpBudget = 50 * time.Millisecond
	slot := h.mcpSemaphore()
	slot <- struct{}{}
	release := time.AfterFunc(3*time.Second, func() { <-slot })
	defer release.Stop()
	called := false
	type outcome struct {
		err     error
		elapsed time.Duration
	}
	done := make(chan outcome, 1)
	go func() {
		start := time.Now()
		err := h.ChangeMCPUse(t.Context(), func() error {
			called = true
			return nil
		})
		done <- outcome{err: err, elapsed: time.Since(start)}
	}()
	var got outcome
	select {
	case got = <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("ChangeMCPUse did not return: the wait for the slot ignored its 50ms budget")
	}
	if !errors.Is(got.err, ErrMCPBusy) {
		t.Fatalf("ChangeMCPUse = %v, want ErrMCPBusy", got.err)
	}
	if got.elapsed >= time.Second {
		t.Fatalf("the wait for the slot lasted %s, want it under 1s with a 50ms budget", got.elapsed)
	}
	if called {
		t.Fatal("the change ran while another MCP operation held the slot")
	}
}
