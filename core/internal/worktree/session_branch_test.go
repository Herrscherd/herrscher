package worktree

import (
	"context"
	"testing"
	"time"
)

type stuckBranches struct{}

func (stuckBranches) Branch(string) string { return "" }

func (stuckBranches) BranchAt(ctx context.Context, _ string) (string, error) {
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(10 * time.Second):
		return "stale", nil
	}
}

func TestCheckedOutBranchGivesUpOnAReadThatHangs(t *testing.T) {
	start := time.Now()
	got := CheckedOutBranch(t.Context(), stuckBranches{}, "/wt/alpha")
	if got != "" {
		t.Fatalf("CheckedOutBranch = %q, want an empty branch when the read hangs", got)
	}
	if elapsed := time.Since(start); elapsed > 8*time.Second {
		t.Fatalf("CheckedOutBranch took %s, want the read bounded", elapsed)
	}
}
