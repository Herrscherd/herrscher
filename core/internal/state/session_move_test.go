package state

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestSetMovedSessionKeepsItsGatewaysAndRules(t *testing.T) {
	st := NewState(filepath.Join(t.TempDir(), "state.json"))
	sess := Session{
		Name:          "alpha",
		Worktree:      "/wt/origin",
		ResumeToken:   "tok",
		Gateways:      []string{"relay"},
		ApprovalRules: []string{"ask Bash(git push*)"},
	}
	if err := st.AddSessionInSlot(sess, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.SetMovedSession("alpha", "spare", "/wt/destination", "tok"); err != nil {
		t.Fatal(err)
	}
	moved, _ := st.FindSession("alpha")
	if moved.Host != "spare" || moved.Worktree != "/wt/destination" {
		t.Fatalf("session = host %q worktree %q, want the destination", moved.Host, moved.Worktree)
	}
	if !slices.Equal(moved.Gateways, []string{"relay"}) || !slices.Equal(moved.ApprovalRules, []string{"ask Bash(git push*)"}) {
		t.Fatalf("gateways %v rules %v, a move must not touch them", moved.Gateways, moved.ApprovalRules)
	}
}
