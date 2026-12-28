package host

import (
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestAStartupNoticeWithoutASessionIsKeptForTheFirstSessionOnce(t *testing.T) {
	table := newSessionTable(clitext.NewMessages(), nil, nil)
	var delivered []string
	table.notices = noticesHeardBy(func(session string, event contracts.Event) {
		delivered = append(delivered, session+" "+event.Notice.Code.Key())
	})
	table.raise(func() []string { return nil }, ledgerUnreadable())
	table.tellHeld("first")
	table.tellHeld("second")
	if !slices.Equal(delivered, []string{"first " + contracts.CodeOperatorLedgerUnreadable.Key()}) {
		t.Fatalf("delivered = %v, want the held notice once, to the first session that starts", delivered)
	}
}

func TestTheFirstRegisteredSessionReceivesTheHeldNotice(t *testing.T) {
	table := newSessionTable(clitext.NewMessages(), nil, nil)
	var delivered []string
	table.notices = noticesHeardBy(func(session string, _ contracts.Event) {
		delivered = append(delivered, session)
	})
	table.raise(func() []string { return nil }, ledgerUnreadable())
	table.register(testDriver(driverNeeds{name: "first"}))
	table.register(testDriver(driverNeeds{name: "second"}))
	if !slices.Equal(delivered, []string{"first"}) {
		t.Fatalf("delivered to %v, want the first registered session only", delivered)
	}
}

func TestTheRemovalAdviceNamesWhatRemovingTheFileForgets(t *testing.T) {
	messages := clitext.NewMessages()
	english, err := messages.Text(i18n.English, clitext.HostFaultLedgerWithoutToken, nil)
	if err != nil {
		t.Fatalf("en text: %v", err)
	}
	french, err := messages.Text(i18n.French, clitext.HostFaultLedgerWithoutToken, nil)
	if err != nil {
		t.Fatalf("fr text: %v", err)
	}
	for _, tc := range []struct{ text, phrase string }{
		{english, "forgets the sign in links still waiting to be withdrawn"},
		{french, "oublie aussi les liens de connexion encore en attente de retrait"},
	} {
		if !strings.Contains(tc.text, tc.phrase) || strings.Contains(tc.text, "operator-posts") || strings.Contains(tc.text, "/") {
			t.Fatalf("removal advice = %q, want %q and no path", tc.text, tc.phrase)
		}
	}
}

func TestASessionRegisteredWhileTheNoticeIsHeldReceivesIt(t *testing.T) {
	table := newSessionTable(clitext.NewMessages(), nil, nil)
	var delivered []string
	table.notices = noticesHeardBy(func(session string, _ contracts.Event) {
		delivered = append(delivered, session)
	})
	sessions := func() []string {
		table.register(testDriver(driverNeeds{name: "late"}))
		return nil
	}
	operatorThrough(table).Raise(sessions, ledgerUnreadable())
	if !slices.Equal(delivered, []string{"late"}) {
		t.Fatalf("delivered to %v, want the notice to reach the session that registered during the read", delivered)
	}
}

func ledgerUnreadable() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeOperatorLedgerUnreadable, Args: []contracts.Arg{contracts.Text("Family", "alpha")}}
}

func renderNoticeIn(t *testing.T, lang i18n.Language, notice contracts.Notice) string {
	t.Helper()
	text, err := contracts.NewRenderer().Render(lang, notice)
	if err != nil {
		t.Fatalf("render %s: %v", notice.Code.Key(), err)
	}
	return text
}
