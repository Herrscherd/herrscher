package supervisor

import (
	"context"
	"testing"
)

func TestALocalBridgeIsPreparedBeforeEachLaunch(t *testing.T) {
	s := New(context.Background(), Needs{Bin: "/bin/true", Layout: testLayout(t)})
	var prepared []string
	s.needs.LocalPrepare = func(_ context.Context, sess Session) { prepared = append(prepared, sess.Worktree) }
	for range 2 {
		s.runBridgeCommand(t.Context(), Session{Name: "worker", Worktree: "/work/tree"})
	}
	if len(prepared) != 2 || prepared[0] != "/work/tree" {
		t.Fatalf("prepared = %q, want the worktree readied before each of the two launches", prepared)
	}
}
