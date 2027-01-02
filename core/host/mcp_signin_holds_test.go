package host

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/session/signinwait"
)

type silentRequest struct{}

func (silentRequest) Post(context.Context, contracts.Notice) signinwait.Withdraw {
	return func(context.Context) {}
}

func (silentRequest) Tell(context.Context, contracts.Notice) signinwait.Withdraw {
	return func(context.Context) {}
}

func TestAHeldTurnIsRecordedWhileItsSignInIsAskedAndForgottenWhenWithdrawn(t *testing.T) {
	desk := &signInDesk{holds: signinwait.NewHolds()}
	announcer := signinwait.Announcer{
		Show:    func(context.Context, contracts.Notice) {},
		Open:    func() signinwait.Request { return silentRequest{} },
		Tell:    func(context.Context, contracts.Notice) {},
		Command: func(string) string { return "" },
	}
	withdraw := desk.askHeld(t.Context(), "one", announcer, []string{"docs", "post"})
	if server, held := desk.holds.WaitingFor("one"); !held || server != "docs" {
		t.Fatalf("WaitingFor = %q, %t, want docs held while asked", server, held)
	}
	withdraw(t.Context())
	if _, held := desk.holds.WaitingFor("one"); held {
		t.Fatal("the turn is still held after its request was withdrawn")
	}
}

func TestAnAwaitedSignInIsListedUntilTheTurnStops(t *testing.T) {
	fixture := newSignInFixture(t, signInWatchdog)
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	done := runAwaitSignIns(ctx, fixture.driver)
	awaitAnnouncement(t, fixture.notice)
	table := &sessionTable{holds: fixture.holds}
	if server, held := table.WaitingFor("alpha"); !held || server != signInTestServer {
		t.Fatalf("WaitingFor = %q, %t, want %s while the turn is held", server, held, signInTestServer)
	}
	stop()
	if outcome := awaitOutcome(t, done); outcome != signinwait.Stopped {
		t.Fatalf("outcome = %v, want the turn stopped", outcome)
	}
	if _, held := table.WaitingFor("alpha"); held {
		t.Fatal("the stopped turn is still listed as waiting")
	}
}
