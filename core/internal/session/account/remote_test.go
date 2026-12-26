package account_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/conversation"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/session/account"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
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

func remoteEndOn(transport *hungTransport, limits account.Bounds) account.Remote {
	return account.NewRemoteWithin("", sessionmove.RemoteWorktree{Run: transport, Bin: "herrscher", Instance: "instance", Dir: carryDir, Backend: backendfixture.Kind}, limits)
}

func TestSetAccountOnAHungMachineReturnsWithinItsBoundAndKeepsTheSession(t *testing.T) {
	f := newCarryFixture(t, carrySession("box"), threeMessages()...)
	transport := &hungTransport{}
	end := remoteEndOn(transport, account.Bounds{Check: time.Second, Carry: 50 * time.Millisecond, Uncarry: time.Second})
	released := 0
	claim := func(string) (func(), bool) { return func() { released++ }, true }
	ends := func(account.Session) (account.End, error) { return end, nil }

	started := time.Now()
	err := account.New(f.needs(claim, ends)).Set(t.Context(), toPro())
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("set-account took %v on a hung machine, want it bounded", elapsed)
	}
	if !errors.Is(err, account.ErrHostFailed) {
		t.Fatalf("err = %v, want account.ErrHostFailed", err)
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
	end := remoteEndOn(transport, account.Bounds{Uncarry: time.Second})
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()

	if err := end.Uncarry(cancelled, "pro", "copy"); err != nil {
		t.Fatalf("uncarry = %v", err)
	}
	if !transport.uncarried || transport.uncarryCtxErr != nil {
		t.Fatalf("uncarry must not inherit the cancellation, uncarried = %v, ctx err = %v", transport.uncarried, transport.uncarryCtxErr)
	}
}

func TestRemoteAccountFaultsKeepTheBadValueAndUnsupportedConversationRefusals(t *testing.T) {
	if err := account.HostFault(fmt.Errorf("check: %w", sessionmove.ErrBadValue)); !errors.Is(err, account.ErrBadName) {
		t.Fatalf("bad value: err = %v, want account.ErrBadName", err)
	}
	if err := account.HostFault(fmt.Errorf("carry: %w", conversation.ErrUnsupported)); !errors.Is(err, account.ErrConversation) {
		t.Fatalf("unsupported conversation: err = %v, want account.ErrConversation", err)
	}
}

func TestCheckAccountChoiceSkipsTheCheckForTheVendorDefaultAndNative(t *testing.T) {
	end := &fakeEnd{}
	for _, choice := range []string{"", contracts.NativeProfile} {
		if err := account.CheckChoice(t.Context(), end, choice); err != nil {
			t.Fatalf("account.CheckChoice(%q) = %v", choice, err)
		}
	}
	if len(end.checked) != 0 {
		t.Fatalf("vendor default and native must not be checked on the host: %v", end.checked)
	}
	if err := account.CheckChoice(t.Context(), end, "pro"); err != nil {
		t.Fatalf("account.CheckChoice(pro) = %v", err)
	}
	if want := []string{"pro"}; !slices.Equal(end.checked, want) {
		t.Fatalf("checked = %v, want %v", end.checked, want)
	}
}

func TestTheCarryBoundOfAnAccountChangeIsTwoMinutes(t *testing.T) {
	if got := account.DefaultBounds().Carry; got != 2*time.Minute {
		t.Fatalf("carry bound = %v, want 2m0s", got)
	}
}

func hostAnswering(t *testing.T, script string) account.Remote {
	t.Helper()
	bin := t.TempDir() + "/herrscher"
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return account.NewRemote("build1", sessionmove.RemoteWorktree{
		Run: runner.Local{}, Bin: bin, Instance: "instance", Dir: "/", Backend: backendfixture.Kind,
	})
}

func TestTheRefusalOfAHostAccountNamesTheCommandThatConnectsIt(t *testing.T) {
	end := hostAnswering(t, "echo 'herrscher-move-fault: profile-unavailable' >&2; exit 1")
	err := end.Check(t.Context(), "perso")
	if !errors.Is(err, account.ErrAbsentThere) {
		t.Fatalf("err = %v, want account.ErrAbsentThere", err)
	}
	command := "herrscher account add " + backendfixture.Kind + " perso --host build1"
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		if text, _ := clitext.NewMessages().ErrorText(lang, err); !strings.Contains(text, command) {
			t.Fatalf("refusal in %s = %q, want the command %q", lang, text, command)
		}
	}
}

func TestTheSuggestedCommandOfAHostAccountIsSafeToPaste(t *testing.T) {
	refusal := &account.AbsentError{Vendor: backendfixture.Kind, Name: "x; id", Host: "$(id)"}
	want := "herrscher account add " + backendfixture.Kind + " 'x; id' --host '$(id)'"
	if text := refusal.Error(); !strings.Contains(text, want) {
		t.Fatalf("refusal = %q, want the command %q", text, want)
	}
}

func TestAnImpossibleAccountNameIsRefusedWithoutAskingTheHost(t *testing.T) {
	asked := t.TempDir() + "/asked"
	end := hostAnswering(t, "touch "+asked)
	for _, name := range []string{"x; id", "../x", "a/b", "$(id)"} {
		if err := end.Check(t.Context(), name); !errors.Is(err, account.ErrBadName) {
			t.Fatalf("check(%q) = %v, want account.ErrBadName", name, err)
		}
	}
	if _, err := os.Stat(asked); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the host was asked, stat err = %v", err)
	}
}
