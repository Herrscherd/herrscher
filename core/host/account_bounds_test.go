package host

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/conversation"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type hungTransport struct {
	uncarried     bool
	uncarryCtxErr error
}

func (h *hungTransport) Command(ctx context.Context, _ string, argv ...string) *exec.Cmd {
	if slices.Contains(argv, string(sessionmove.OpCarry)) {
		return exec.CommandContext(ctx, "sleep", "30")
	}
	if slices.Contains(argv, string(sessionmove.OpUncarry)) {
		h.uncarried = true
		h.uncarryCtxErr = ctx.Err()
	}
	return exec.CommandContext(ctx, "true")
}

func (h *hungTransport) Describe() string { return "hung box" }

func remoteEndOn(transport *hungTransport, bounds accountBounds) remoteAccounts {
	return remoteAccounts{
		remote: sessionmove.RemoteWorktree{Run: transport, Bin: "herrscher", Instance: "instance", Dir: carryDir, Backend: backendfixture.Kind},
		bounds: bounds,
	}
}

func TestSetAccountOnAHungMachineReturnsWithinItsBoundAndKeepsTheSession(t *testing.T) {
	f := newCarryFixture(t, carrySession("box"), threeMessages()...)
	transport := &hungTransport{}
	end := remoteEndOn(transport, accountBounds{check: time.Second, carry: 50 * time.Millisecond, uncarry: time.Second})
	released := 0
	claim := func(string) (func(), bool) { return func() { released++ }, true }
	ends := func(state.Session) (accountEnd, error) { return end, nil }

	started := time.Now()
	_, err := setSessionAccount(context.Background(), clitext.NewMessages(), i18n.French, f.store, claim, ends, "alpha", "pro", false)
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("set-account took %v on a hung machine, want it bounded", elapsed)
	}
	if !errors.Is(err, errRemoteAccount) {
		t.Fatalf("err = %v, want errRemoteAccount", err)
	}
	if released != 1 {
		t.Fatalf("the turn reservation was released %d times, want once", released)
	}
	if sess := f.session(); sess.Account != "perso" || sess.ResumeToken != "tok" {
		t.Fatalf("a hung change must leave the session as it was: %+v", sess)
	}
	if !transport.uncarried || transport.uncarryCtxErr != nil {
		t.Fatalf("the undo must run on a live context, uncarried = %v, ctx err = %v", transport.uncarried, transport.uncarryCtxErr)
	}
}

func TestRemoteUncarryRunsEvenWhenTheCommandContextIsCancelled(t *testing.T) {
	transport := &hungTransport{}
	end := remoteEndOn(transport, accountBounds{uncarry: time.Second})
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()

	if err := end.uncarry(cancelled, "pro", "copy"); err != nil {
		t.Fatalf("uncarry = %v", err)
	}
	if !transport.uncarried || transport.uncarryCtxErr != nil {
		t.Fatalf("uncarry must not inherit the cancellation, uncarried = %v, ctx err = %v", transport.uncarried, transport.uncarryCtxErr)
	}
}

func TestRemoteAccountFaultsKeepTheBadValueAndUnsupportedConversationRefusals(t *testing.T) {
	if err := remoteAccountFault(fmt.Errorf("check: %w", sessionmove.ErrBadValue)); !errors.Is(err, errAccountBadValue) {
		t.Fatalf("bad value: err = %v, want errAccountBadValue", err)
	}
	if err := remoteAccountFault(fmt.Errorf("carry: %w", conversation.ErrUnsupported)); !errors.Is(err, errConversationAccount) {
		t.Fatalf("unsupported conversation: err = %v, want errConversationAccount", err)
	}
}

func TestCheckAccountChoiceSkipsTheCheckForTheVendorDefaultAndNative(t *testing.T) {
	end := &fakeEnd{}
	for _, choice := range []string{noProfileChoice, nativeChoice} {
		if err := checkAccountChoice(context.Background(), end, choice); err != nil {
			t.Fatalf("checkAccountChoice(%q) = %v", choice, err)
		}
	}
	if len(end.checked) != 0 {
		t.Fatalf("vendor default and native must not be checked on the host: %v", end.checked)
	}
	if err := checkAccountChoice(context.Background(), end, "pro"); err != nil {
		t.Fatalf("checkAccountChoice(pro) = %v", err)
	}
	if want := []string{"pro"}; !slices.Equal(end.checked, want) {
		t.Fatalf("checked = %v, want %v", end.checked, want)
	}
}

func TestTheCarryBoundOfAnAccountChangeIsTwoMinutes(t *testing.T) {
	if got := defaultAccountBounds().carry; got != 2*time.Minute {
		t.Fatalf("carry bound = %v, want 2m0s", got)
	}
}
