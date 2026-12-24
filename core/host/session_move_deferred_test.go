package host

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestMoveFromItsOwnTurnReturnsAtOnceAndRunsAfterTheTurn(t *testing.T) {
	f := newMoveFixture(t, banyanOnBox(), provisioned("spare"))
	busy := true
	f.deps.claim = func(string) (func(), bool) {
		if busy {
			return nil, false
		}
		return func() {}, true
	}
	var deferred []func(context.Context)
	f.deps.spawn = func(run func(context.Context)) bool { deferred = append(deferred, run); return true }

	reply, err := f.deps.run(authz.WithPrincipal(t.Context(), authz.SessionPrincipal("alpha")), moveInput("alpha", "spare"))
	if err != nil {
		t.Fatalf("own-turn move: %v", err)
	}
	if !strings.Contains(reply, "alpha") || !strings.Contains(reply, "spare") {
		t.Fatalf("reply = %q, want the deferred move named", reply)
	}
	if calls := f.log.snapshot(); len(calls) != 0 || len(f.restart) != 0 || len(deferred) != 1 {
		t.Fatalf("the move ran before its turn ended: calls %v, restarts %v, deferred %d", calls, f.restart, len(deferred))
	}

	busy = false
	deferred[0](context.Background())

	if sess, _ := f.st.FindSession("alpha"); sess.Host != "spare" || sess.Worktree != "/srv/work/moved" {
		t.Fatalf("session after the deferred move = host %q worktree %q, want the destination", sess.Host, sess.Worktree)
	}
	if len(f.restart) != 1 || len(f.seeded) != 0 {
		t.Fatalf("restarts = %v, seeded = %v: a move that succeeds seeds nothing", f.restart, f.seeded)
	}
}

func TestDeferredMoveFailureIsSeededIntoTheSession(t *testing.T) {
	f := newMoveFixture(t, banyanOnBox(), provisioned("spare"))
	f.deps.sides = func(context.Context, state.Session, string) (moveTarget, error) {
		return moveTarget{}, errMoveScratch
	}
	var deferred []func(context.Context)
	f.deps.spawn = func(run func(context.Context)) bool { deferred = append(deferred, run); return true }

	if _, err := f.deps.run(authz.WithPrincipal(t.Context(), authz.SessionPrincipal("alpha")), moveInput("alpha", "spare")); err != nil {
		t.Fatalf("own-turn move: %v", err)
	}
	deferred[0](context.Background())

	if sess, _ := f.st.FindSession("alpha"); sess.Host != "" {
		t.Fatalf("a failed deferred move changed the host to %q", sess.Host)
	}
	reason := localizeHostError(f.deps.messages, f.deps.cliMessages, i18n.English, errMoveScratch).Error()
	if len(f.seeded) != 1 || !strings.Contains(f.seeded[0], "alpha") || !strings.Contains(f.seeded[0], "spare") || !strings.Contains(f.seeded[0], reason) {
		t.Fatalf("seeded = %q, want one notice naming alpha and spare with the reason %q", f.seeded, reason)
	}
}

func TestSecondDeferredMoveOfASessionIsRefusedWhileOneWaits(t *testing.T) {
	f := newMoveFixture(t, banyanOnBox(), provisioned("spare"), provisioned("third"))
	var deferred []func(context.Context)
	f.deps.spawn = func(run func(context.Context)) bool { deferred = append(deferred, run); return true }
	ctx := authz.WithPrincipal(t.Context(), authz.SessionPrincipal("alpha"))

	if _, err := f.deps.run(ctx, moveInput("alpha", "spare")); err != nil {
		t.Fatalf("first deferred move: %v", err)
	}
	if _, err := f.deps.run(ctx, moveInput("alpha", "third")); !errors.Is(err, errMovePending) {
		t.Fatalf("second deferred move = %v, want errMovePending", err)
	}
	if len(deferred) != 1 {
		t.Fatalf("deferred runs = %d, want the refused request to start nothing", len(deferred))
	}

	deferred[0](context.Background())
	if _, err := f.deps.run(ctx, moveInput("alpha", "third")); err != nil || len(deferred) != 2 {
		t.Fatalf("move asked once the first ran: err %v, deferred runs %d", err, len(deferred))
	}
}

func TestDeferredMoveRechecksTheHostAtExecution(t *testing.T) {
	f := newMoveFixture(t, banyanOnBox(), provisioned("spare"))
	var deferred []func(context.Context)
	f.deps.spawn = func(run func(context.Context)) bool { deferred = append(deferred, run); return true }
	if _, err := f.deps.run(authz.WithPrincipal(t.Context(), authz.SessionPrincipal("alpha")), moveInput("alpha", "spare")); err != nil {
		t.Fatalf("own-turn move: %v", err)
	}
	if err := f.st.SetMovedSession("alpha", "spare", "/srv/work/moved", "tok"); err != nil {
		t.Fatal(err)
	}

	deferred[0](context.Background())

	if calls := f.log.snapshot(); len(calls) != 0 || len(f.restart) != 0 {
		t.Fatalf("a session already on its destination was moved again: calls %v, restarts %v", calls, f.restart)
	}
	reason := localizeHostError(f.deps.messages, f.deps.cliMessages, i18n.English, errMoveSameHost).Error()
	if len(f.seeded) != 1 || !strings.Contains(f.seeded[0], reason) {
		t.Fatalf("seeded = %q, want one notice carrying %q", f.seeded, reason)
	}
}

func TestDeferredMoveStopsWhenTheSessionIsGone(t *testing.T) {
	f := newMoveFixture(t, banyanOnBox(), provisioned("spare"))
	var deferred []func(context.Context)
	f.deps.spawn = func(run func(context.Context)) bool { deferred = append(deferred, run); return true }
	if _, err := f.deps.run(authz.WithPrincipal(t.Context(), authz.SessionPrincipal("alpha")), moveInput("alpha", "spare")); err != nil {
		t.Fatalf("own-turn move: %v", err)
	}
	if _, err := f.st.RemoveSession("alpha"); err != nil {
		t.Fatal(err)
	}

	deferred[0](context.Background())

	if calls := f.log.snapshot(); len(calls) != 0 || len(f.restart) != 0 {
		t.Fatalf("a removed session was moved: calls %v, restarts %v", calls, f.restart)
	}
	if len(f.seeded) != 1 || !strings.Contains(f.seeded[0], "alpha") {
		t.Fatalf("seeded = %q, want one notice naming the session that is gone", f.seeded)
	}
}

func TestWaitingMoveRetriesTheClaimUntilTheTurnEnds(t *testing.T) {
	f := newMoveFixture(t, banyanOnBox(), provisioned("spare"))
	attempts := 0
	f.deps.claim = func(string) (func(), bool) {
		attempts++
		return func() {}, attempts >= 3
	}
	f.deps.wait = moveWaitPolicy{poll: time.Millisecond, limit: time.Minute}
	input := contracts.Input{Args: map[string]string{paramName: "alpha", paramMoveHost: "spare", paramMoveWait: "true"}}

	if _, err := f.deps.run(WithLocalOperator(t.Context()), input); err != nil {
		t.Fatalf("waiting move: %v", err)
	}
	if attempts != 3 {
		t.Fatalf("claim attempts = %d, want the move to wait through two busy claims", attempts)
	}
	if sess, _ := f.st.FindSession("alpha"); sess.Host != "spare" {
		t.Fatalf("host after the waiting move = %q, want spare", sess.Host)
	}
}
