package host

import (
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestSignInWaitNamesTheOldestFailedSessionOfTheProbedAccount(t *testing.T) {
	start := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	sessions := []state.Session{
		{Name: "alpha", Vendor: backendfixture.Kind, Account: "work"},
		{Name: "zeta", Vendor: backendfixture.Kind},
		{Name: "gone", Vendor: backendfixture.Kind, Account: "work", Archived: true},
		{Name: "remote", Vendor: backendfixture.Kind, Account: "work", Host: "elsewhere"},
		{Name: "other", Vendor: "vendor-b", Account: "work"},
		{Name: "home", Vendor: backendfixture.Kind, Account: "home"},
	}
	var waits signInWaits
	waits.fail("zeta", start)
	waits.fail("alpha", start.Add(time.Minute))
	for _, name := range []string{"gone", "remote", "other", "home"} {
		waits.fail(name, start.Add(-time.Hour))
	}
	cases := []struct {
		name      string
		account   contracts.ProfileName
		isDefault bool
		want      string
	}{
		{name: "the named account keeps only its own sessions", account: "work", want: "alpha"},
		{name: "the default account also takes the sessions that follow it", account: "work", isDefault: true, want: "zeta"},
		{name: "a session on another account is not waiting here", account: "other-account"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := waits.waiting(sessions, backendfixture.Kind, tc.account, tc.isDefault)
			switch {
			case tc.want == "" && got != nil:
				t.Fatalf("waiting = %+v, want none", got)
			case tc.want != "" && (got == nil || got.Session != tc.want):
				t.Fatalf("waiting = %+v, want session %q", got, tc.want)
			}
		})
	}
}

func TestSignInWaitIsAbsentOnceTheSessionIsForgotten(t *testing.T) {
	var waits signInWaits
	sessions := []state.Session{{Name: "main", Vendor: backendfixture.Kind}}
	waits.fail("main", time.Now())
	waits.clear("main")
	if got := waits.waiting(sessions, backendfixture.Kind, "", true); got != nil {
		t.Fatalf("waiting = %+v after the session opened a turn, want none", got)
	}
}

func TestSignInWaitOfANilTrackerIsAbsent(t *testing.T) {
	var waits *signInWaits
	waits.clear("main")
	waits.fail("main", time.Now())
	if got := waits.waiting([]state.Session{{Name: "main"}}, backendfixture.Kind, "", true); got != nil {
		t.Fatalf("waiting = %+v on a nil tracker, want none", got)
	}
}

func TestAFailedOrdinaryTurnWaitsUntilTheSessionRunsAgain(t *testing.T) {
	sess := state.Session{Person: authz.LocalPersonID, Name: "main", Vendor: backendfixture.Kind}
	h, st := newMarkHub(t, t.TempDir(), sess)
	agent := newStandInAgent()
	d := testDriver(driverNeeds{
		name: "main",
		link: agent.link(),
		gate: noBudgetGate{},
		sink: h.liveSink(sess),
	})
	agent.answers(t, d, inputFrame("question"), contracts.Event{T: eventwire.EventReply, Done: true, Outcome: contracts.TurnFailed})
	if got := h.sessions.turnWaits.waiting(st.SnapshotSessions(), backendfixture.Kind, "", true); got == nil || got.Session != "main" {
		t.Fatalf("waiting = %+v after a failed turn, want session main", got)
	}
	next := newStandInAgent()
	again := testDriver(driverNeeds{
		name: "main",
		link: next.link(),
		gate: noBudgetGate{},
		sink: h.liveSink(sess),
	})
	next.answers(t, again, inputFrame("again"), contracts.Event{T: eventwire.EventReply, Text: "ok", Done: true})
	if got := h.sessions.turnWaits.waiting(st.SnapshotSessions(), backendfixture.Kind, "", true); got != nil {
		t.Fatalf("waiting = %+v after a turn that succeeded, want none", got)
	}
}
