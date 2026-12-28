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

func tapShell(t *testing.T, watch *shellWatch, event contracts.Event) {
	t.Helper()
	sess, ok := watch.store.FindSession("alpha")
	if !ok {
		t.Fatal("no session alpha")
	}
	watch.follow(sess.Incarnation, event)
}

func TestPreReviewKeepsAPassedCheckAfterItsTurnEnds(t *testing.T) {
	st := sessionforgetest.State(t, sessiongittest.Edited(t), "")
	reg := checkoutsRegistry(t, st)
	watch := newShellWatch(st)
	tapShell(t, watch, checkEvent("make check", contracts.ToolCallStarted))
	tapShell(t, watch, checkEvent("", contracts.ToolCallSucceeded))
	tapShell(t, watch, turnEnd())

	got := string(changesJSON(t, reg)["preReview"])
	if !strings.Contains(got, `"check":{"command":"make check","state":"passed"}`) {
		t.Fatalf("preReview = %s, want the passed check after the turn", got)
	}
}

func TestPreReviewDropsARunningCheckWhenItsTurnEnds(t *testing.T) {
	st := sessionforgetest.State(t, sessiongittest.Edited(t), "")
	reg := checkoutsRegistry(t, st)
	watch := newShellWatch(st)
	tapShell(t, watch, checkEvent("make check", contracts.ToolCallStarted))
	tapShell(t, watch, turnEnd())

	if _, present := changesJSON(t, reg)["preReview"]; present {
		t.Fatal("preReview still shows a check that was running when its turn ended")
	}
}

func TestACheckFollowsItsSessionRenamedDuringTheTurn(t *testing.T) {
	st := sessionforgetest.State(t, sessiongittest.Edited(t), "")
	watch := newShellWatch(st)
	sess, ok := st.FindSession("alpha")
	if !ok {
		t.Fatal("no session alpha")
	}
	watch.follow(sess.Incarnation, checkEvent("make check", contracts.ToolCallStarted))
	if err := st.RenameSession("alpha", "beta"); err != nil {
		t.Fatal(err)
	}
	watch.follow(sess.Incarnation, checkEvent("", contracts.ToolCallSucceeded))
	if run, known := st.CheckRunOf("beta"); !known || run.State != "passed" {
		t.Fatalf("check of the renamed session = %+v known=%v, want passed", run, known)
	}
	if _, known := st.CheckRunOf("alpha"); known {
		t.Fatal("the old name still reports the check")
	}
}
