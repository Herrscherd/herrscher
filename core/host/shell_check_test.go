package host

import (
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit/sessiongittest"
)

func checkEvent(command string, outcome contracts.ToolCallState) contracts.Event {
	return contracts.Event{ToolCall: &contracts.ToolCall{ID: "c1", Tool: "shell", State: outcome, Command: command}}
}

func turnEnd() contracts.Event {
	return contracts.Event{T: eventwire.EventReply, Done: true}
}

func tapShell(t *testing.T, h *hub, event contracts.Event) {
	t.Helper()
	sess, ok := h.st.FindSession("alpha")
	if !ok {
		t.Fatal("no session alpha")
	}
	h.followShells(sess.Incarnation, event)
}

func TestPreReviewKeepsAPassedCheckAfterItsTurnEnds(t *testing.T) {
	st := sessionforgetest.State(t, sessiongittest.Edited(t), "")
	reg := checkoutsRegistry(t, st)
	h := &hub{st: st}
	tapShell(t, h, checkEvent("make check", contracts.ToolCallStarted))
	tapShell(t, h, checkEvent("", contracts.ToolCallSucceeded))
	tapShell(t, h, turnEnd())

	got := string(changesJSON(t, reg)["preReview"])
	if !strings.Contains(got, `"check":{"command":"make check","state":"passed"}`) {
		t.Fatalf("preReview = %s, want the passed check after the turn", got)
	}
}

func TestPreReviewDropsARunningCheckWhenItsTurnEnds(t *testing.T) {
	st := sessionforgetest.State(t, sessiongittest.Edited(t), "")
	reg := checkoutsRegistry(t, st)
	h := &hub{st: st}
	tapShell(t, h, checkEvent("make check", contracts.ToolCallStarted))
	tapShell(t, h, turnEnd())

	if _, present := changesJSON(t, reg)["preReview"]; present {
		t.Fatal("preReview still shows a check that was running when its turn ended")
	}
}

func TestACheckFollowsItsSessionRenamedDuringTheTurn(t *testing.T) {
	st := sessionforgetest.State(t, sessiongittest.Edited(t), "")
	h := &hub{st: st}
	st.OnSessionRenamed(h.shells.Rename)
	sess, ok := st.FindSession("alpha")
	if !ok {
		t.Fatal("no session alpha")
	}
	h.followShells(sess.Incarnation, checkEvent("make check", contracts.ToolCallStarted))
	if err := st.RenameSession("alpha", "beta"); err != nil {
		t.Fatal(err)
	}
	h.followShells(sess.Incarnation, checkEvent("", contracts.ToolCallSucceeded))
	if run, known := st.CheckRunOf("beta"); !known || run.State != "passed" {
		t.Fatalf("check of the renamed session = %+v known=%v, want passed", run, known)
	}
	if _, known := st.CheckRunOf("alpha"); known {
		t.Fatal("the old name still reports the check")
	}
}
