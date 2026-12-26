package provision_test

import (
	"context"
	"errors"
	"io"
	"slices"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/provision"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type recordingHosts struct {
	*farHosts

	st      *state.State
	pending [][]string
}

func (r *recordingHosts) MaterializeMCP(ctx context.Context, name, kind string, selection agent.MCPSelection, worktreePath string) error {
	r.pending = append(r.pending, r.st.MCPPendingSessions())
	return r.farHosts.MaterializeMCP(ctx, name, kind, selection, worktreePath)
}

type alwaysFailHosts struct {
	*farHosts
}

func (alwaysFailHosts) MaterializeMCP(context.Context, string, string, agent.MCPSelection, string) error {
	return io.ErrUnexpectedEOF
}

func TestChangeMCPUseRecordsItsSessionsBeforeRegenerating(t *testing.T) {
	bench := newBench(t, "")
	hosts := &recordingHosts{farHosts: &farHosts{}, st: bench.store}
	bench.needs.Hosts = hosts
	bench.add(t, state.Session{Name: "s1", Host: "far", Worktree: t.TempDir()})
	if err := bench.desk().ChangeMCPUse(t.Context(), func() error { return bench.store.SetMCPDefaultUse("alpha", true) }); err != nil {
		t.Fatal(err)
	}
	if len(hosts.pending) != 1 || !slices.Equal(hosts.pending[0], []string{"s1"}) {
		t.Fatalf("the record during the regeneration = %v, want s1 recorded before the files were written", hosts.pending)
	}
}

func TestChangeMCPUseClearsTheRecordOnceEverySessionRegenerates(t *testing.T) {
	bench := newBench(t, "")
	bench.needs.Hosts = &farHosts{}
	bench.add(t, state.Session{Name: "s1", Host: "far", Worktree: t.TempDir()})
	if err := bench.desk().ChangeMCPUse(t.Context(), func() error { return bench.store.SetMCPDefaultUse("alpha", true) }); err != nil {
		t.Fatal(err)
	}
	if got := bench.store.MCPPendingSessions(); len(got) != 0 {
		t.Fatalf("pending sessions after a successful change = %v, want none", got)
	}
}

func TestChangeMCPUseKeepsTheRecordWhenTheRollbackFails(t *testing.T) {
	bench := newBench(t, "")
	bench.needs.Hosts = alwaysFailHosts{&farHosts{}}
	bench.add(t, state.Session{Name: "s1", Host: "far", Worktree: t.TempDir()})
	err := bench.desk().ChangeMCPUse(t.Context(), func() error { return bench.store.SetMCPDefaultUse("alpha", true) })
	if _, ok := errors.AsType[*provision.RefreshError](err); !ok {
		t.Fatalf("ChangeMCPUse = %v, want the refresh failure reported", err)
	}
	if got := bench.store.MCPPendingSessions(); !slices.Equal(got, []string{"s1"}) {
		t.Fatalf("pending sessions after a failed rollback = %v, want s1 kept for the operator", got)
	}
}

func TestChangeMCPUseReportsARollbackThatCouldNotPutTheSetBack(t *testing.T) {
	bench := newBench(t, "")
	bench.needs.Hosts = alwaysFailHosts{&farHosts{}}
	bench.add(t, state.Session{Name: "s1", Host: "far", Worktree: t.TempDir()})
	err := bench.desk().ChangeMCPUse(t.Context(), func() error { return bench.store.SetMCPDefaultUse("alpha", true) })
	rollback, ok := errors.AsType[*provision.RollbackError](err)
	if !ok {
		t.Fatalf("ChangeMCPUse = %v, want a RollbackError when the rollback fails", err)
	}
	if rollback.Cause == nil || rollback.Rollback == nil {
		t.Fatalf("RollbackError = %+v, want both the cause and the rollback failure", rollback)
	}
	if _, ok := errors.AsType[*provision.RefreshError](rollback.Cause); !ok {
		t.Fatalf("cause = %v, want the refresh failure that started the rollback", rollback.Cause)
	}
}

func TestAChangeGivesUpAtItsDeadlineWhileAnotherHoldsTheSlot(t *testing.T) {
	bench := newBench(t, "")
	bench.needs.Budget = 50 * time.Millisecond
	desk := bench.desk()
	entered, release := make(chan struct{}), make(chan struct{})
	holder := make(chan error, 1)
	go func() {
		holder <- desk.ChangeMCPUse(t.Context(), func() error {
			close(entered)
			<-release
			return nil
		})
	}()
	<-entered
	called := false
	waiter := make(chan error, 1)
	go func() {
		waiter <- desk.ChangeMCPUse(t.Context(), func() error {
			called = true
			return nil
		})
	}()
	select {
	case err := <-waiter:
		if !errors.Is(err, provision.ErrBusy) {
			t.Errorf("ChangeMCPUse = %v, want ErrBusy", err)
		}
	case <-time.After(10 * time.Second):
		t.Error("ChangeMCPUse did not return: the wait for the slot ignored its 50ms budget")
	}
	close(release)
	if err := <-holder; err != nil {
		t.Errorf("the change that held the slot = %v, want it done", err)
	}
	if called {
		t.Error("the change ran while another operation held the slot")
	}
}
