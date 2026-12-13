package host

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestAnAccessAnswerIsParsedOnlyWithItsPrefixAndAKnownScope(t *testing.T) {
	id, scope, ok := parseAccessPick(accessPickPrefix + "req1:always")
	if !ok || id != "req1" || scope != accessAlways {
		t.Fatalf("parse = (%q, %v, %v), want (req1, always, true)", id, scope, ok)
	}
	for _, value := range []string{"req1:always", accessPickPrefix + "req1", accessPickPrefix + "req1:maybe"} {
		if _, _, ok := parseAccessPick(value); ok {
			t.Fatalf("parseAccessPick(%q) accepted", value)
		}
	}
}

func TestOnlyTheOwnerAnswersAnAccessQuestion(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	table := newAccessTable()
	req := &accessRequest{id: "req1", connection: shareTestConnection, person: "ana", owner: state.LocalPersonID, answer: make(chan accessScope, 1)}
	release := table.add(req)
	defer release()

	if err := answerAccessPick(context.Background(), store, table, accessPickPrefix+"req1:always"); !errors.Is(err, errAccessNotOwner) {
		t.Fatalf("stranger answer err = %v, want errAccessNotOwner", err)
	}
	if _, pending := table.lookup("req1"); !pending {
		t.Fatal("a refused answer closed the question")
	}

	owner := withLocalPrincipal(context.Background())
	if err := answerAccessPick(owner, store, table, accessPickPrefix+"req1:deny"); err != nil {
		t.Fatalf("owner answer: %v", err)
	}
	if got := <-req.answer; got != accessDeny {
		t.Fatalf("answer = %v, want deny", got)
	}
}

func TestAnAnswerToAnExpiredQuestionIsRefused(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	table := newAccessTable()
	err := answerAccessPick(withLocalPrincipal(context.Background()), store, table, accessPickPrefix+"gone:once")
	if !errors.Is(err, errNoPendingChoice) {
		t.Fatalf("err = %v, want errNoPendingChoice", err)
	}
}

func TestAOnceGrantIsSpentByTheFirstLease(t *testing.T) {
	table := newAccessTable()
	table.grant(shareTestConnection, "ana")
	if !table.takeGrant(shareTestConnection, "ana") {
		t.Fatal("first take refused the grant")
	}
	if table.takeGrant(shareTestConnection, "ana") {
		t.Fatal("second take reused a once grant")
	}
}

func TestAnAlwaysAccessPersistsAReadShareWithItsOrigin(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	if err := putAccessShare(store, shareTestConnection, "ana", state.ShareOriginChat); err != nil {
		t.Fatalf("putAccessShare: %v", err)
	}
	share, found := store.ShareOf(shareTestConnection, "ana")
	if !found {
		t.Fatal("no share after always")
	}
	if share.Level != string(accessLevel) || share.Origin != state.ShareOriginChat {
		t.Fatalf("share = level %q origin %q, want %q and %q", share.Level, share.Origin, accessLevel, state.ShareOriginChat)
	}
}

func TestAQuestionWithoutAnyOwnerSessionIsUnanswered(t *testing.T) {
	store := shareTestStore(t, shareTestConnection)
	sessions := newSessionTable(newHostMessages(), nil, fixedLanguageSource(i18n.English), nil)
	_, err := sessions.askAccess(context.Background(), store, shareTestConnection, "ana", time.Second)
	if !errors.Is(err, errAccessUnanswered) {
		t.Fatalf("err = %v, want errAccessUnanswered", err)
	}
}
