package account_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/session/account"
	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type restartRecorder struct {
	t          *testing.T
	st         *state.State
	err        error
	released   *bool
	restarts   []string
	accounts   []string
	tokens     []string
	unreleased []bool
}

func (r *restartRecorder) restart(_ context.Context, name string) error {
	sess, ok := r.st.FindSession(name)
	if !ok {
		r.t.Fatalf("restart of unknown session %q", name)
	}
	r.restarts = append(r.restarts, name)
	r.accounts = append(r.accounts, sess.Account)
	r.tokens = append(r.tokens, sess.ResumeToken)
	if r.released != nil {
		r.unreleased = append(r.unreleased, !*r.released)
	}
	return r.err
}

func trackedClaim(released *bool) turnClaim {
	return func(string) (func(), bool) {
		return func() { *released = true }, true
	}
}

func setAccountWith(f carryFixture, claim turnClaim, restart func(ctx context.Context, name string) error) error {
	f.t.Helper()
	needs := f.needs(claim, f.localEnd)
	needs.Restart = restart
	return account.New(needs).Set(f.t.Context(), toPro())
}

func TestSetAccountRestartsTheBridgeOnlyOnceTheNewAccountAndTokenAreSaved(t *testing.T) {
	f := newCarryFixture(t, carrySession(""), threeMessages()...)
	released := false
	rec := &restartRecorder{t: t, st: f.store, released: &released}

	if err := setAccountWith(f, trackedClaim(&released), rec.restart); err != nil {
		t.Fatal(err)
	}
	if len(rec.restarts) != 1 || rec.restarts[0] != "alpha" {
		t.Fatalf("restarts = %v, want one restart of alpha", rec.restarts)
	}
	if rec.accounts[0] != "pro" || rec.tokens[0] == "tok" || rec.tokens[0] == "" {
		t.Fatalf("the restarted bridge sees account %q and token %q, want the new account and a carried token", rec.accounts[0], rec.tokens[0])
	}
}

func TestSetAccountHoldsTheTurnClaimThroughTheRestart(t *testing.T) {
	f := newCarryFixture(t, carrySession(""), threeMessages()...)
	released := false
	rec := &restartRecorder{t: t, st: f.store, released: &released}

	if err := setAccountWith(f, trackedClaim(&released), rec.restart); err != nil {
		t.Fatal(err)
	}
	if len(rec.unreleased) != 1 || !rec.unreleased[0] {
		t.Fatalf("the claim must still be held when the bridge restarts: %v", rec.unreleased)
	}
	if !released {
		t.Fatal("the turn claim must be released once the change is done")
	}
}

func TestSetAccountReleasesTheTurnClaimWhenTheRestartFails(t *testing.T) {
	f := newCarryFixture(t, carrySession(""), threeMessages()...)
	released := false
	failure := errors.New("bridge refused to start")
	rec := &restartRecorder{t: t, st: f.store, released: &released, err: failure}

	err := setAccountWith(f, trackedClaim(&released), rec.restart)
	if !errors.Is(err, failure) {
		t.Fatalf("err = %v, want the restart failure", err)
	}
	if !released {
		t.Fatal("a failed restart must still release the turn claim")
	}
}

func TestSetAccountRefusesAClaimedSessionWithTheSingleSessionSentinel(t *testing.T) {
	f := newCarryFixture(t, carrySession(""), threeMessages()...)
	rec := &restartRecorder{t: t, st: f.store}

	err := setAccountWith(f, idleClaim(true), rec.restart)
	if !errors.Is(err, lifecycle.ErrInTurn) {
		t.Fatalf("err = %v, want lifecycle.ErrInTurn", err)
	}
	if len(rec.restarts) != 0 {
		t.Fatalf("a refused change must restart nothing: %v", rec.restarts)
	}
}

func TestSetAccountRetriesTheRestartOnARerunAfterItFailed(t *testing.T) {
	f := newCarryFixture(t, carrySession(""), threeMessages()...)
	released := false
	failure := errors.New("bridge refused to start")
	rec := &restartRecorder{t: t, st: f.store, released: &released, err: failure}

	err := setAccountWith(f, trackedClaim(&released), rec.restart)
	if !errors.Is(err, account.ErrSavedWithoutRestart) || !errors.Is(err, failure) {
		t.Fatalf("err = %v, want the saved-account sentinel wrapping the restart failure", err)
	}
	if got := f.session().Account; got != "pro" {
		t.Fatalf("account = %q, want pro: the change is recorded even when the restart fails", got)
	}

	rec.err = nil
	if err := setAccountWith(f, trackedClaim(&released), rec.restart); err != nil {
		t.Fatalf("rerun err = %v, want the restart to succeed", err)
	}
	if len(rec.restarts) != 2 {
		t.Fatalf("restarts = %v, want the rerun to restart the bridge a second time", rec.restarts)
	}
}

func TestSetAccountRestartsTheBridgeWithoutAResumeToken(t *testing.T) {
	sess := carrySession("")
	sess.ResumeToken = ""
	f := newCarryFixture(t, sess)
	released := false
	rec := &restartRecorder{t: t, st: f.store, released: &released}

	if err := setAccountWith(f, trackedClaim(&released), rec.restart); err != nil {
		t.Fatal(err)
	}
	if len(rec.restarts) != 1 || rec.accounts[0] != "pro" || rec.tokens[0] != "" {
		t.Fatalf("restarts = %v, accounts = %v, tokens = %v; want one restart with pro and no token", rec.restarts, rec.accounts, rec.tokens)
	}
}
