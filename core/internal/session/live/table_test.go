package live

import (
	"errors"
	"slices"
	"testing"
	"testing/synctest"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/session/turnqueue"
)

func tableOf(sessions ...*fixture) *Table {
	table := &Table{}
	for _, session := range sessions {
		table.Register(session.Session)
	}
	return table
}

func TestTheTableFindsTheSessionsThatRun(t *testing.T) {
	beta, alpha := newFixture("beta", plain), newFixture("alpha", plain)
	table := tableOf(beta, alpha)
	if got := table.Names(); !slices.Equal(got, []string{"alpha", "beta"}) {
		t.Fatalf("names = %v, want alpha then beta", got)
	}
	if table.Lookup("alpha") != alpha.Session || !table.Live("beta") || table.Live("ghost") {
		t.Fatal("the table does not find each session under its own name")
	}
	if !table.Unregister(alpha.Session) || table.Live("alpha") {
		t.Fatal("alpha is still in the table")
	}
}

func TestAStoppedSessionDoesNotTakeOutTheOneThatReplacedIt(t *testing.T) {
	former, current := newFixture("alpha", plain), newFixture("alpha", plain)
	table := tableOf(former, current)
	if table.Unregister(former.Session) {
		t.Fatal("the former session says it was in the table")
	}
	if table.Lookup("alpha") != current.Session {
		t.Fatal("the former session took out the one that replaced it")
	}
}

func TestAQuestionGoesToTheRunningSessionBeforeTheOneOfASingleTurn(t *testing.T) {
	running, passing := newFixture("alpha", plain), newFixture("alpha", plain)
	table := &Table{}
	table.Observe(passing.Session)
	if table.Asking("alpha") != passing.Session || table.Live("alpha") {
		t.Fatal("the session of a single turn must answer the questions without running in the table")
	}
	table.Register(running.Session)
	if table.Asking("alpha") != running.Session {
		t.Fatal("the running session must answer first")
	}
	table.Unregister(running.Session)
	table.Forget(running.Session)
	if table.Asking("alpha") != passing.Session {
		t.Fatal("another session ended the single turn")
	}
	table.Forget(passing.Session)
	if table.Asking("alpha") != nil {
		t.Fatal("an ended session still answers the questions")
	}
}

func TestASessionThatDoesNotRunTakesNothing(t *testing.T) {
	table := &Table{}
	taken := map[string]bool{
		"interrupt": table.Interrupt("ghost"),
		"pick":      table.Pick("ghost", "yes"),
		"seed":      table.Seed("ghost", "relis"),
		"attempt":   table.SeedAttempt("ghost", "relis", backlog.Handoff{}),
		"tell":      table.Tell(t.Context(), "ghost", contracts.Notice{Code: contracts.CodeSessionProjectSet}),
		"resume":    table.ResumableAfter(pause.DayCost),
	}
	for deed, done := range taken {
		if done {
			t.Errorf("%s reached a session that does not run", deed)
		}
	}
	if _, open := table.TurnStartedAt("ghost"); open {
		t.Error("a session that does not run has a turn")
	}
	if table.Working("ghost") {
		t.Error("a session that does not run is said to work")
	}
	if text, busy := table.ActivityOf("ghost"); busy {
		t.Errorf("a session that does not run is busy with %q", text)
	}
	if err := table.HandOver(t.Context(), newFixture("alpha", plain).Session, "m1", "ghost", "relis"); !errors.Is(err, turnqueue.ErrNotWaiting) {
		t.Errorf("handing a message over to a session that does not run = %v, want it said not to wait", err)
	}
	table.RefuseSeed("ghost", "relis", backlog.Handoff{})
	table.PostponeResume("ghost")
	table.Relay(t.Context(), "ghost", contracts.Event{T: eventwire.EventProject})
	table.KeptTurnsAbandonment("ghost")(t.Context())
}

func TestAnAttemptedTaskIsRefusedInSilence(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture("alpha", plain)
		table := tableOf(fx)
		if !table.SeedAttempt("alpha", "premier", backlog.Handoff{}) {
			t.Fatal("the first task was not taken")
		}
		if table.SeedAttempt("alpha", "second", backlog.Handoff{}) {
			t.Fatal("a full session took a task")
		}
		if got := fx.shown(eventwire.EventAbandoned); len(got) != 0 {
			t.Fatalf("an attempt announced %v, want nothing", got)
		}
		table.RefuseSeed("alpha", "second", backlog.Handoff{})
		if got := fx.shown(eventwire.EventAbandoned); !slices.Equal(got, []string{"second"}) {
			t.Fatalf("the refusal announced %v, want second", got)
		}
	})
}

func TestTheTableTellsWhatTheRunningTurnDoes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture("alpha", plain)
		table := tableInATurn(t, fx)
		if _, open := table.TurnStartedAt("alpha"); !open {
			t.Fatal("the running turn has no start")
		}
		if !table.Working("alpha") {
			t.Fatal("a session in a turn is said to be idle")
		}
		fx.says <- contracts.Event{T: eventwire.EventStatus, Text: "lecture du dépôt"}
		synctest.Wait()
		if got, busy := table.ActivityOf("alpha"); !busy || got != "lecture du dépôt" {
			t.Fatalf("activity = %q (%v), want the status of the running turn", got, busy)
		}
		fx.says <- contracts.Event{T: eventwire.EventReply, Text: "relu", Done: true}
		synctest.Wait()
		if _, open := table.TurnStartedAt("alpha"); open {
			t.Fatal("the ended turn is still open")
		}
		if table.Working("alpha") {
			t.Fatal("a session is said to work after its turn")
		}
		if got, busy := table.ActivityOf("alpha"); busy {
			t.Fatalf("activity = %q after the turn, want nothing", got)
		}
	})
}

func TestTheTableReachesTheFollowersOfASession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture("alpha", plain)
		table := tableInATurn(t, fx)
		if !table.Tell(t.Context(), "alpha", contracts.Notice{Code: contracts.CodeSessionProjectSet}) {
			t.Fatal("the notice reached no session")
		}
		table.Relay(t.Context(), "alpha", contracts.Event{T: eventwire.EventProject, Text: "lib"})
		synctest.Wait()
		if got := fx.screen.noticed(); !slices.Equal(got, []contracts.Code{contracts.CodeSessionProjectSet}) {
			t.Fatalf("the followers received the notices %v, want the project one", got)
		}
		if got := fx.screen.texts(eventwire.EventProject); len(got) != 0 {
			t.Fatalf("the followers received %v during the turn, want it after", got)
		}
		fx.says <- contracts.Event{T: eventwire.EventReply, Text: "relu", Done: true}
		synctest.Wait()
		if got := fx.screen.texts(eventwire.EventProject); !slices.Equal(got, []string{"lib"}) {
			t.Fatalf("the followers received the project events %v, want lib", got)
		}
	})
}

func tableInATurn(t *testing.T, fx *fixture) *Table {
	t.Helper()
	table := tableOf(fx)
	fx.start(t)
	if !table.Seed("alpha", "relis") {
		t.Fatal("the task was not taken")
	}
	synctest.Wait()
	fx.hears(t, "relis")
	return table
}

func TestTheInterruptionOfASessionReachesItsAgent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := newFixture("alpha", plain)
		table := tableOf(fx)
		fx.start(t)
		table.Seed("alpha", "relis")
		synctest.Wait()
		fx.hears(t, "relis")
		if !table.Interrupt("alpha") {
			t.Fatal("the running session was not found")
		}
		synctest.Wait()
		select {
		case event := <-fx.heard:
			if event.T != eventwire.EventInterrupt {
				t.Fatalf("the agent heard %s, want the interruption", event.T)
			}
		default:
			t.Fatal("the agent was not interrupted")
		}
	})
}
