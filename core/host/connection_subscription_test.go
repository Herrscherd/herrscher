package host

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/connection"
)

func TestSubscriptionFlagIsRecordedAtCreation(t *testing.T) {
	catalog := connectionTestCatalog(t, "")
	st := connectionTestState(t)
	input := connectionInput(map[string]string{connRefParam: "testbackend:work", connSubscriptionParam: "true"})
	if _, err := addConnection(WithLocalOperator(t.Context()), clitext.NewMessages(), i18n.English, st, catalog.over(st), input); err != nil {
		t.Fatal(err)
	}
	if !st.ConnectionSubscription("testbackend:work") {
		t.Fatal("a connection added with --subscription must be recorded as a subscription")
	}
}

func TestConnectionAddedWithoutTheFlagCountsAsAPI(t *testing.T) {
	catalog := connectionTestCatalog(t, "")
	st := connectionTestState(t)
	if _, err := addConnection(WithLocalOperator(t.Context()), clitext.NewMessages(), i18n.English, st, catalog.over(st), connectionInput(map[string]string{connRefParam: "testbackend:work"})); err != nil {
		t.Fatal(err)
	}
	if st.ConnectionSubscription("testbackend:work") {
		t.Fatal("a connection added without --subscription must count as an API key")
	}
}

func TestSubscriptionRefusesATokenAndStoresNothing(t *testing.T) {
	catalog := connectionTestCatalog(t, "")
	st := connectionTestState(t)
	input := connectionInput(map[string]string{connRefParam: "testbackend:work", connSubscriptionParam: "true", connTokenParam: "true"})
	_, err := addConnectionWithToken(WithLocalOperator(t.Context()), clitext.NewMessages(), i18n.English, st, catalog.over(st), secretSource{}, connection.Tokens{}, input)
	if !errors.Is(err, errConnectionAuthConflict) {
		t.Fatalf("err = %v, want the subscription and token conflict", err)
	}
	if rows := connectionRowsOf(t, catalog, st); len(rows) != 0 {
		t.Fatalf("rows = %+v, want none after the refusal", rows)
	}
}

func TestUnknownConnectionIsNotASubscription(t *testing.T) {
	st := connectionTestState(t)
	if st.ConnectionSubscription("testbackend:missing") {
		t.Fatal("a connection the marks do not hold must count as an API key")
	}
}
