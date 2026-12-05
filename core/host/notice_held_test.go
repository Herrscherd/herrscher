package host

import (
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestAStartupNoticeWithoutASessionIsKeptForTheFirstSessionOnce(t *testing.T) {
	notices := &noticeSlot{}
	notices.hold(noticeLedgerUnreadable, map[string]any{noticeParamFamily: "drive"})
	var delivered []string
	notices.deliverHeld("early")
	notices.bind(func(session, key string, _ map[string]any) {
		delivered = append(delivered, session+" "+key)
	})
	notices.deliverHeld("first")
	notices.deliverHeld("second")
	if !slices.Equal(delivered, []string{"first " + noticeLedgerUnreadable}) {
		t.Fatalf("delivered = %v, want the held notice once, to the first session that starts", delivered)
	}
}

func TestTheFirstRegisteredSessionReceivesTheHeldNotice(t *testing.T) {
	notices := &noticeSlot{}
	notices.hold(noticeLedgerUnreadable, map[string]any{noticeParamFamily: "drive"})
	var delivered []string
	notices.bind(func(session, _ string, _ map[string]any) {
		delivered = append(delivered, session)
	})
	table := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	table.onRegister = notices.deliverHeld
	table.register("first", newSessionDriver(newHostMessages(), clitext.NewMessages(), "first", nil, nil, nil, nil))
	table.register("second", newSessionDriver(newHostMessages(), clitext.NewMessages(), "second", nil, nil, nil, nil))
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
	notices := &noticeSlot{}
	var delivered []string
	notices.bind(func(session, _ string, _ map[string]any) {
		delivered = append(delivered, session)
	})
	table := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	table.onRegister = notices.deliverHeld
	sessions := func() []string {
		table.register("late", newSessionDriver(newHostMessages(), clitext.NewMessages(), "late", nil, nil, nil, nil))
		return nil
	}
	unreadableLedgerNotice(notices, sessions)("drive")
	if !slices.Equal(delivered, []string{"late"}) {
		t.Fatalf("delivered to %v, want the notice to reach the session that registered during the read", delivered)
	}
}
