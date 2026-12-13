package host

import (
	"context"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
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
	var deferred []func()
	f.deps.spawn = func(run func()) { deferred = append(deferred, run) }

	reply, err := f.deps.run(withSessionPrincipal(t.Context(), "alpha"), moveInput("alpha", "spare"))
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
	deferred[0]()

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
	var deferred []func()
	f.deps.spawn = func(run func()) { deferred = append(deferred, run) }

	if _, err := f.deps.run(withSessionPrincipal(t.Context(), "alpha"), moveInput("alpha", "spare")); err != nil {
		t.Fatalf("own-turn move: %v", err)
	}
	deferred[0]()

	if sess, _ := f.st.FindSession("alpha"); sess.Host != "" {
		t.Fatalf("a failed deferred move changed the host to %q", sess.Host)
	}
	reason := localizeHostError(f.deps.messages, f.deps.cliMessages, i18n.English, errMoveScratch).Error()
	if len(f.seeded) != 1 || !strings.Contains(f.seeded[0], "alpha") || !strings.Contains(f.seeded[0], "spare") || !strings.Contains(f.seeded[0], reason) {
		t.Fatalf("seeded = %q, want one notice naming alpha and spare with the reason %q", f.seeded, reason)
	}
}
