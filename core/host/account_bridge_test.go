package host

import (
	"context"
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/manager"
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

func (r *restartRecorder) RestartWithResume(string, string) error { return nil }

func (r *restartRecorder) RestartBridge(name string) error {
	sess, ok := findSession(r.st, name)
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

func setAccountWith(ctx context.Context, f carryFixture, claim turnClaim) (string, error) {
	return setSessionAccount(ctx, f.messages, clitext.NewMessages(), i18n.French, f.store, claim, "alpha", "pro", false)
}

func TestSetAccountRestartsTheBridgeOnlyOnceTheNewAccountAndTokenAreSaved(t *testing.T) {
	f := newCarryFixture(t, carrySession(""), threeMessages()...)
	released := false
	rec := &restartRecorder{t: t, st: f.store, released: &released}

	if _, err := setAccountWith(withRestarter(context.Background(), rec), f, trackedClaim(&released)); err != nil {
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

	if _, err := setAccountWith(withRestarter(context.Background(), rec), f, trackedClaim(&released)); err != nil {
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

	_, err := setAccountWith(withRestarter(context.Background(), rec), f, trackedClaim(&released))
	if !errors.Is(err, failure) {
		t.Fatalf("err = %v, want the restart failure", err)
	}
	if !released {
		t.Fatal("a failed restart must still release the turn claim")
	}
}

func TestSetAccountWithoutADaemonSavesTheAccountAndRestartsNothing(t *testing.T) {
	f := newCarryFixture(t, carrySession(""), threeMessages()...)
	released := false

	if _, err := setAccountWith(context.Background(), f, trackedClaim(&released)); err != nil {
		t.Fatal(err)
	}
	if sess := f.session(); sess.Account != "pro" {
		t.Fatalf("account = %q, want pro", sess.Account)
	}
}

func TestSetAccountRefusesAProfileChangeOnAnotherMachine(t *testing.T) {
	sess := state.Session{Name: "alpha", Vendor: "testbackend", Account: "perso", Dir: carryDir, Host: "remote-box"}
	f := newCarryFixture(t, sess)
	released := false

	if _, err := setAccountWith(context.Background(), f, trackedClaim(&released)); err == nil {
		t.Fatal("a profile change on a remote session must be refused: the remote resolves accounts in its own store")
	}
	if got := f.session(); got.Account != "perso" {
		t.Fatalf("a refused change must leave the account as it was: %q", got.Account)
	}
	if !released {
		t.Fatal("a refused change must release the turn claim")
	}
}

func TestSetAccountRefusesAClaimedSessionWithTheSingleSessionSentinel(t *testing.T) {
	f := newCarryFixture(t, carrySession(""), threeMessages()...)
	rec := &restartRecorder{t: t, st: f.store}

	_, err := setAccountWith(withRestarter(context.Background(), rec), f, idleClaim(true))
	if !errors.Is(err, manager.ErrSessionInTurn) {
		t.Fatalf("err = %v, want manager.ErrSessionInTurn", err)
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
	ctx := withRestarter(context.Background(), rec)

	_, err := setAccountWith(ctx, f, trackedClaim(&released))
	if !errors.Is(err, errAccountSavedRestart) || !errors.Is(err, failure) {
		t.Fatalf("err = %v, want the saved-account sentinel wrapping the restart failure", err)
	}
	if got := f.session().Account; got != "pro" {
		t.Fatalf("account = %q, want pro: the change is recorded even when the restart fails", got)
	}

	rec.err = nil
	if _, err := setAccountWith(ctx, f, trackedClaim(&released)); err != nil {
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

	if _, err := setAccountWith(withRestarter(context.Background(), rec), f, trackedClaim(&released)); err != nil {
		t.Fatal(err)
	}
	if len(rec.restarts) != 1 || rec.accounts[0] != "pro" || rec.tokens[0] != "" {
		t.Fatalf("restarts = %v, accounts = %v, tokens = %v; want one restart with pro and no token", rec.restarts, rec.accounts, rec.tokens)
	}
}
