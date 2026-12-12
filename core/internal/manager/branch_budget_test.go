package manager

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

type hangingWT struct{ *fakeWT }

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
			if err := st.AddSession(state.Session{Name: name, Worktree: filepath.Join(t.TempDir(), name)}); err != nil {
				t.Fatal(err)
			}
		}
		start := time.Now()
		if _, err := h.sessionListRun(context.Background(), contracts.Input{JSON: true}); err != nil {
			t.Fatalf("session list: %v", err)
		}
		if elapsed := time.Since(start); elapsed > worktree.SessionsBranchBudget {
			t.Fatalf("session list took %s, want its branch reads bounded by %s", elapsed, worktree.SessionsBranchBudget)
		}
	})
}
