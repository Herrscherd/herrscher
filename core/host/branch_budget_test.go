package host

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

const listingBranchBudget = 5 * time.Second

type hangingBranches struct{}

func (hangingBranches) Branch(string) string { return "" }

func (hangingBranches) BranchAt(ctx context.Context, _ string) (string, error) {
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(time.Minute):
		return "stale", nil
	}
}

func hangingWorktreeSessions(t *testing.T, count int) *state.State {
	t.Helper()
	st := state.NewState(filepath.Join(t.TempDir(), "s.json"))
	for i := range count {
		name := fmt.Sprintf("s%d", i)
		if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: name, Worktree: filepath.Join(t.TempDir(), name)}, nil); err != nil {
			t.Fatal(err)
		}
	}
	return st
}

func TestSessionsGivesUpBranchReadsWithinItsBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := testHub(t, &hub{
			classOf:     noConnectorVerbs,
			messages:    newHostMessages(),
			cliMessages: clitext.NewMessages(),
			warnings:    io.Discard,
			st:          hangingWorktreeSessions(t, 4),
			branches:    hangingBranches{},
			partDir:     t.TempDir(),
			folds:       transcripts.NewCache(discardLogger()),
			live:        make(map[string]liveSession),
		})
		start := time.Now()
		infos := h.Sessions()
		if elapsed := time.Since(start); elapsed > listingBranchBudget {
			t.Fatalf("Sessions took %s, want its branch reads bounded by %s", elapsed, listingBranchBudget)
		}
		if len(infos) != 4 {
			t.Fatalf("Sessions returned %d sessions, want all 4 listed", len(infos))
		}
	})
}

func TestSessionOverviewGivesUpBranchReadsWithinItsBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		reg := cli.NewRegistry(clitext.NewMessages())
		overview := mustCmd(sessionOverviewVerb(overviewSource{
			st:        hangingWorktreeSessions(t, 4),
			branches:  hangingBranches{},
			partDir:   t.TempDir(),
			sessions:  newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil),
			approvals: newApprovalTableWithNoMountedLeaf(io.Discard),
			folds:     transcripts.NewCache(discardLogger()),
			seen:      newSeenTable(time.Now()),
		}))
		if err := reg.Add(overview); err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		if _, err := reg.Dispatch(t.Context(), []string{nsSession, "overview"}); err != nil {
			t.Fatalf("session overview: %v", err)
		}
		if elapsed := time.Since(start); elapsed > listingBranchBudget {
			t.Fatalf("session overview took %s, want its branch reads bounded by %s", elapsed, listingBranchBudget)
		}
	})
}

func TestSessionInfoGivesUpBranchReadsWithinItsBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		reg := cli.NewRegistry(clitext.NewMessages())
		info := mustCmd(sessionInfoVerb(
			hangingWorktreeSessions(t, 4),
			t.TempDir(),
			newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil),
			nil,
			transcripts.NewCache(discardLogger()),
			hangingBranches{},
		))
		if err := reg.Add(info); err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		if _, err := reg.Dispatch(t.Context(), []string{nsSession, "info"}); err != nil {
			t.Fatalf("session info: %v", err)
		}
		if elapsed := time.Since(start); elapsed > listingBranchBudget {
			t.Fatalf("session info took %s, want its branch reads bounded by %s", elapsed, listingBranchBudget)
		}
	})
}
