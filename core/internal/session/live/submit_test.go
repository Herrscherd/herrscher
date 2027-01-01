package live

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
)

func TestAMessageReachesTheQueueOfTheSessionItNames(t *testing.T) {
	alpha, beta := newFixture("alpha", plain), newFixture("beta", plain)
	table := tableOf(alpha, beta)
	if err := table.Submit(t.Context(), "beta", gateway.Inbound{Author: "leo", Text: "relis"}); err != nil {
		t.Fatal(err)
	}
	if got := beta.queued(); !slices.Equal(got, []string{"relis"}) || len(alpha.queued()) != 0 {
		t.Fatalf("beta holds %v and alpha %v, want the message in beta", got, alpha.queued())
	}
}

func TestAMessageForASessionThatDoesNotRunIsRefusedWithItsName(t *testing.T) {
	err := tableOf().Submit(t.Context(), "ghost", gateway.Inbound{Text: "relis"})
	refusal, ok := errors.AsType[*NotRunningError](err)
	if !ok || refusal.Name != "ghost" {
		t.Fatalf("err = %v, want ghost told as not running", err)
	}
	notice := contracts.NoticeOf(err)
	if notice.Code != contracts.CodeSessionNotFound || !names(notice, "ghost") {
		t.Fatalf("notice = %v %v, want the session not found by its name", notice.Code, notice.Args)
	}
	if got, want := err.Error(), `no live session named "ghost"`; got != want {
		t.Fatalf("log = %q, want %q", got, want)
	}
}

func TestAMessageBetweenSessionsNamesTheOneThatWroteIt(t *testing.T) {
	beta := newFixture("beta", plain)
	if err := tableOf(beta).SendBetween(t.Context(), "beta", "alpha", "relis"); err != nil {
		t.Fatal(err)
	}
	item, ok := beta.Backlog.Next()
	if !ok || item.Exchange != (exchange.Exchange{From: "alpha", Genre: exchange.Message}) || eventview.Of(item.Event).Who != "session alpha" {
		t.Fatalf("queued %+v by %q, want the message of alpha", item.Exchange, eventview.Of(item.Event).Who)
	}
}

func TestARoutedMessageIsToldToThoseWhoFollowTheParent(t *testing.T) {
	lead, worker := newFixture("lead", plain), newFixture("worker", plain)
	table := tableOf(lead, worker)
	if err := table.SubmitRouted(t.Context(), "lead", "worker", gateway.Inbound{Text: "relis"}); err != nil {
		t.Fatal(err)
	}
	if got := worker.queued(); !slices.Equal(got, []string{"relis"}) || len(lead.queued()) != 0 {
		t.Fatalf("worker holds %v and lead %v, want the message in worker", got, lead.queued())
	}
	told := lead.shown(contracts.EventStatus)
	if len(told) != 1 {
		t.Fatalf("lead told %v, want the name of the child once", told)
	}
	if err := table.SubmitRouted(t.Context(), "lead", "ghost", gateway.Inbound{Text: "relis"}); err == nil {
		t.Fatal("a child that does not run took a message")
	}
	if got := lead.shown(contracts.EventStatus); len(got) != len(told) {
		t.Fatalf("lead told %v after a refused message", got)
	}
}

func TestTheRefusalsOfARunningSessionSpeakTheLanguageOfTheirReader(t *testing.T) {
	messages := clitext.NewMessages()
	for _, refused := range []struct {
		err             error
		log, en, french string
	}{
		{
			err: &ChoiceRefusedError{Name: "revue"}, log: `session "revue" did not take this choice`,
			en: `the session "revue" did not take this choice`, french: "la session « revue » n'a pas pris ce choix",
		},
		{
			err: &NoTurnError{Name: "revue"}, log: `session "revue" has no turn in flight`,
			en: `the session "revue" has no turn in flight`, french: "la session « revue » n'a aucun tour en cours",
		},
	} {
		if got := refused.err.Error(); got != refused.log {
			t.Fatalf("log = %q, want %q", got, refused.log)
		}
		for lang, want := range map[i18n.Language]string{i18n.English: refused.en, i18n.French: refused.french} {
			if got, translated := messages.ErrorText(lang, refused.err); !translated || got != want {
				t.Fatalf("%v reads %q, want %q", lang, got, want)
			}
		}
	}
}

func TestARefusedChoiceKeepsItsCauseAndItsNotice(t *testing.T) {
	err := &ChoiceRefusedError{Name: "revue"}
	if !errors.Is(err, ErrNoPendingChoice) {
		t.Fatal("the refusal lost its cause")
	}
	if notice := err.Notice(); notice.Code != contracts.CodeChoiceRefused || !names(notice, "revue") {
		t.Fatalf("notice = %v %v, want the choice of revue refused", notice.Code, notice.Args)
	}
}

func names(notice contracts.Notice, session string) bool {
	return len(notice.Args) == 1 && notice.Args[0].Name() == clitext.ParamName && fmt.Sprint(notice.Args[0].Value()) == session
}
