package admission

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func TestEveryDeclaredRefusalIsKnown(t *testing.T) {
	scene := newWorld(t)
	index := scene.Commands.Index()
	if err := scene.Refusals.Check(index); err != nil {
		t.Fatal(err)
	}
	err := NewRefusals(nil, nil).Check(index)
	unknown, found := errors.AsType[*UnknownRefusalError](err)
	if !found || unknown.Path != "role grant" || unknown.Key != string(errOwnerCommand.Key()) {
		t.Fatalf("a refusal nobody lists = %v, want role grant named", err)
	}
	text, _ := clitext.NewMessages().ErrorText(i18n.French, unknown)
	if !strings.Contains(text, "role grant") {
		t.Errorf("the fault reads %q", text)
	}
}

func TestARefusalIsToldFromAFault(t *testing.T) {
	refusals := NewRefusals(nil, []error{errOwnerCommand})
	for _, refusal := range slices.Concat(refusals.Sentinels(), []error{Denied("no"), &PersonError{Person: "leo"}}) {
		if !refusals.Contains(fmt.Errorf("session send: %w", refusal)) {
			t.Errorf("%v is not seen as a refusal", refusal)
		}
	}
	if refusals.Contains(errors.New("the disk is full")) {
		t.Error("a fault is seen as a refusal")
	}
}

func TestTheChatReasonFollowsTheRefusal(t *testing.T) {
	refusals := NewRefusals(nil, []error{errOwnerCommand})
	for _, tc := range []struct {
		refusal error
		want    clitext.Key
	}{
		{ErrIdentityUnlinked, clitext.AccessRefusalIdentityUnlinked},
		{ErrScopedAnswerRole, clitext.AccessRefusalNeedsRole},
		{&DeniedError{Refusal: authz.Refusal{Kind: authz.RefusalNeedsRole}}, clitext.AccessRefusalNeedsRole},
		{&DeniedError{Refusal: authz.Refusal{Kind: authz.RefusalOtherPerson}}, clitext.AccessRefusalOtherPerson},
		{&DeniedError{Refusal: authz.Refusal{Kind: authz.RefusalNoRole}}, clitext.AccessRefusalGeneric},
		{Denied("no"), clitext.AccessRefusalGeneric},
		{DeniedBecause(errors.New("no")), clitext.AccessRefusalGeneric},
		{errOwnerCommand, clitext.AccessRefusalGeneric},
	} {
		if got := refusals.ChatReason(tc.refusal); got != tc.want {
			t.Errorf("%v reads %s, want %s", tc.refusal, got, tc.want)
		}
	}
}

func TestOnlyAChatIsToldTheShortReason(t *testing.T) {
	chat := Chat{Messages: clitext.NewMessages(), Language: func(string) i18n.Language { return i18n.French }, Refusals: NewRefusals(nil, nil)}
	refusal := &DeniedError{Refusal: authz.Refusal{Kind: authz.RefusalOtherPerson, Verb: "session send", Session: "api", Owner: "leo"}}
	fromChat := contracts.WithPrincipal(t.Context(), stranger)
	shown := chat.Refused(fromChat, "api", refusal)
	refused, found := errors.AsType[*cli.AccessRefusedError](shown)
	if !found || refused.Reason == "" || strings.Contains(refused.Reason, "leo") || !errors.Is(shown, refusal) {
		t.Errorf("the chat reads %v, want a reason that names nobody", shown)
	}
	local := authz.WithPrincipal(t.Context(), authz.Principal{ID: authz.LocalPrincipal})
	if kept := chat.Refused(local, "api", refusal); !errors.Is(kept, refusal) || kept.Error() != refusal.Error() {
		t.Errorf("a verified caller reads %v, want it whole", kept)
	}
	fault := errors.New("the disk is full")
	if kept := chat.Refused(fromChat, "api", fault); !errors.Is(kept, fault) || kept.Error() != fault.Error() {
		t.Errorf("a fault reads %v, want it whole", kept)
	}
	if chat.Refused(fromChat, "api", nil) != nil {
		t.Error("no error became a refusal")
	}
}

func TestEveryRuleRefusalReadsInFrench(t *testing.T) {
	for kind := authz.RefusalOtherSession; kind <= authz.RefusalAttachOther; kind++ {
		refusal := authz.Refusal{Kind: kind, Verb: "session send", Key: clitext.HostFaultRefusalSessionCreate, Session: "api", OwnSession: "worker", Owner: "leo", Principal: sam, Person: "sam", Held: authz.Human(authz.RoleViewer), Needed: authz.RoleOwner, Level: contracts.LevelAdmin}
		text, known := clitext.NewMessages().ErrorText(i18n.French, &DeniedError{Refusal: refusal})
		if !known || !strings.Contains(text, "session send") || strings.Contains(text, "is refused") {
			t.Errorf("refusal %d reads %q", kind, text)
		}
	}
}

func TestARefusalForACauseReadsInTheLanguageOfTheCaller(t *testing.T) {
	messages := clitext.NewMessages()
	soon := &RestartTooSoonError{Session: "api", Ago: 90 * time.Second}
	refusal := DeniedBecause(soon)
	if refusal.Error() != soon.Error() || !errors.Is(refusal, soon) {
		t.Errorf("the refusal reads %q, want its cause", refusal)
	}
	english, _ := messages.ErrorText(i18n.English, refusal)
	if english != soon.Error() {
		t.Errorf("in English it reads %q, want %q", english, soon)
	}
	french, _ := messages.ErrorText(i18n.French, refusal)
	if want := "herrscher : la session « api » a déjà redémarré le démon il y a 1m30s ; une session ne le redémarre qu'une fois toutes les 10m0s."; french != want {
		t.Errorf("in French it reads %q, want %q", french, want)
	}
	if text, _ := messages.ErrorText(i18n.French, DeniedBecause(errors.New("the disk is full"))); text != "the disk is full" {
		t.Errorf("a cause without a translation reads %q", text)
	}
}
