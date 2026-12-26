package manager

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

const listingBranchBudget = 5 * time.Second

type hangingWT struct{ *fakeWT }

func (hangingWT) DropBranch(context.Context, string, worktree.BranchCreation) (bool, error) {
	return false, nil
}

func (hangingWT) BranchAt(ctx context.Context, _ string) (string, error) {
	<-ctx.Done()
	return "", ctx.Err()
}

func TestSessionListJSONGivesUpBranchReadsWithinItsBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h, _, _, wt, _, st := newTestHandler(t, "category")
		h.wt = hangingWT{wt}
		for i := range 4 {
			name := fmt.Sprintf("s%d", i)
			if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: name, Worktree: filepath.Join(t.TempDir(), name)}, nil); err != nil {
				t.Fatal(err)
			}
		}
		start := time.Now()
		if _, err := h.sessionListRun(context.Background(), contracts.Input{JSON: true}); err != nil {
			t.Fatalf("session list: %v", err)
		}
		if elapsed := time.Since(start); elapsed > listingBranchBudget {
			t.Fatalf("session list took %s, want its branch reads bounded by %s", elapsed, listingBranchBudget)
		}
	})
}
