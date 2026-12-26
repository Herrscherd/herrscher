package state

import "testing"

func TestRemovingASessionForgetsItsCheck(t *testing.T) {
	st := newLineCommentSession(t)
	st.SetCheckRun("main", CheckRun{Command: "make check", State: "passed"})
	_, err := st.RemoveSession("main")
	must(t, err)
	must(t, st.AddSessionInSlot(Session{Name: "main"}, nil))
	if _, ok := st.CheckRunOf("main"); ok {
		t.Fatal("a session created under the same name inherited the check of the removed one")
	}
}

func TestRenamingASessionMovesItsCheck(t *testing.T) {
	st := newLineCommentSession(t)
	st.SetCheckRun("main", CheckRun{Command: "make lint", State: "failed"})
	must(t, st.RenameSession("main", "side"))
	if _, ok := st.CheckRunOf("main"); ok {
		t.Fatal("the old name still reports the check after the rename")
	}
	run, ok := st.CheckRunOf("side")
	if !ok || run.Command != "make lint" || run.State != "failed" {
		t.Fatalf("check after rename = %+v ok=%v", run, ok)
	}
}
