package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/accountview"
)

func TestAFailedOrdinaryTurnWaitsUntilTheSessionRunsAgain(t *testing.T) {
	sess := state.Session{Person: authz.LocalPersonID, Name: "main", Vendor: backendfixture.Kind}
	h, st := newMarkHub(t, t.TempDir(), sess)
	agent := newStandInAgent()
	d := testDriver(driverNeeds{
		name: "main",
		link: agent.link(),
		gate: noBudgetGate{},
		sink: h.records.liveSink(sess),
	})
	agent.answers(t, d, inputFrame("question"), contracts.Event{T: eventwire.EventReply, Done: true, Outcome: contracts.TurnFailed})
	if got := accountview.Waiting(h.sessions.turnWaits, st.SnapshotSessions(), backendfixture.Kind, "", true); got == nil || got.Session != "main" {
		t.Fatalf("waiting = %+v after a failed turn, want session main", got)
	}
	next := newStandInAgent()
	again := testDriver(driverNeeds{
		name: "main",
		link: next.link(),
		gate: noBudgetGate{},
		sink: h.records.liveSink(sess),
	})
	next.answers(t, again, inputFrame("again"), contracts.Event{T: eventwire.EventReply, Text: "ok", Done: true})
	if got := accountview.Waiting(h.sessions.turnWaits, st.SnapshotSessions(), backendfixture.Kind, "", true); got != nil {
		t.Fatalf("waiting = %+v after a turn that succeeded, want none", got)
	}
}
