package manager

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type stallingMCPHosts struct {
	*fakeHosts

	stalls    int
	mu        sync.Mutex
	calls     int
	deadlines []time.Time
}

func (s *stallingMCPHosts) MaterializeMCP(ctx context.Context, name, kind string, selection agent.MCPSelection, worktreePath string) error {
	s.mu.Lock()
	s.calls++
	call := s.calls
	deadline, _ := ctx.Deadline()
	s.deadlines = append(s.deadlines, deadline)
	s.mu.Unlock()
	if call <= s.stalls {
		<-ctx.Done()
		return ctx.Err()
	}
	return s.fakeHosts.MaterializeMCP(ctx, name, kind, selection, worktreePath)
}

func TestChangeMCPUseSharesOneOperationDeadlineAndRollsBackWithItsOwnBudget(t *testing.T) {
	h, st := refreshHandler(t)
	h.mcpBudget = 50 * time.Millisecond
	hosts := &stallingMCPHosts{fakeHosts: &fakeHosts{name: "far"}, stalls: 2}
	h.SetHosts(hosts)
	addRefreshSession(t, st, state.Session{Person: authz.LocalPersonID, Name: "s1", Host: "far", Worktree: t.TempDir()})
	addRefreshSession(t, st, state.Session{Person: authz.LocalPersonID, Name: "s2", Host: "far", Worktree: t.TempDir()})
	err := h.ChangeMCPUse(t.Context(), func() error { return st.SetMCPDefaultUse("alpha", true) })
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("ChangeMCPUse = %v, want the operation deadline reported", err)
	}
	hosts.mu.Lock()
	defer hosts.mu.Unlock()
	if hosts.calls != 4 {
		t.Fatalf("MCP writes = %d, want two forward and two rollback writes", hosts.calls)
	}
	if hosts.deadlines[0].IsZero() || !hosts.deadlines[1].Equal(hosts.deadlines[0]) {
		t.Fatalf("forward writes deadlines = %v, want one shared deadline", hosts.deadlines[:2])
	}
	if !hosts.deadlines[2].After(hosts.deadlines[0]) {
		t.Fatalf("rollback deadline %v is not after the operation deadline %v", hosts.deadlines[2], hosts.deadlines[0])
	}
	if names := st.ActiveMCPNames("", "", "s1"); slices.Contains(names, "alpha") {
		t.Fatalf("alpha still active for s1 after rollback: %v", names)
	}
}
