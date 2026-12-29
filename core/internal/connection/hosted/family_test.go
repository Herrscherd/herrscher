package hosted

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

func dueNotice() connector.OperatorNotice {
	return connector.OperatorNotice{ID: "notice-1", Key: "fake.notice.due"}
}

func TestAReminderGoesToTheFirstSessionThatReachesTheOperator(t *testing.T) {
	for _, tc := range []struct {
		want    string
		reached []string
	}{{want: "one", reached: []string{"one", "two"}}, {want: "two", reached: []string{"two"}}} {
		family := familyReaching(t, []string{"one", "two", "three"}, tc.reached...)
		posted, err := family.Deliver(t.Context(), nil, "box", dueNotice())
		if err != nil || !posted {
			t.Fatalf("Deliver = %v, %v, want true once the post was made", posted, err)
		}
		if len(family.posts.reminded) != 1 || family.posts.reminded[0].session != tc.want {
			t.Fatalf("reminded %+v, want %s alone", family.posts.reminded, tc.want)
		}
	}
}

func TestAReminderCarriesTheTextOfTheConnectorInTheLanguageOfTheOperator(t *testing.T) {
	family := familyReaching(t, []string{"one"}, "one")
	if _, err := family.Deliver(t.Context(), nil, "box", dueNotice()); err != nil {
		t.Fatal(err)
	}
	notice := family.posts.reminded[0].notice
	if notice.Code != contracts.CodeConnectorNotice || argOf(notice, noticeText) != i18n.French.String()+":fake.notice.due" {
		t.Fatalf("notice = %+v, want the French text of the connector", notice)
	}
}

func TestAReminderNotPostedIsNotDelivered(t *testing.T) {
	family := familyReaching(t, []string{"one"}, "one")
	family.posts.posted = false
	posted, err := family.Deliver(t.Context(), nil, "box", dueNotice())
	if err != nil || posted {
		t.Fatalf("Deliver = %v, %v, want false when the post did not land so it is tried again", posted, err)
	}
}

func TestAReminderIsHeldBackWhenNoSessionReachesTheOperator(t *testing.T) {
	family := familyReaching(t, []string{"one"})
	posted, err := family.Deliver(t.Context(), nil, "box", dueNotice())
	if err != nil || posted || len(family.posts.reminded) != 0 {
		t.Fatalf("Deliver = %v, %v after %+v, want nothing posted", posted, err, family.posts.reminded)
	}
}

func TestTheOperatorIsToldToReconnectThatInstance(t *testing.T) {
	family := familyReaching(t, nil)
	family.Reconnect(t.Context(), "s1", connectors.Instance{Name: "box", Kind: connectorstest.KindLinked})
	told := family.voice.told
	if len(told) != 1 || told[0].session != "s1" || told[0].notice.Code != contracts.CodeConnectorReconnect {
		t.Fatalf("the operator was told %+v, want one %v beside s1", told, contracts.CodeConnectorReconnect)
	}
	for name, want := range map[string]string{noticeFamily: testFamily, noticeInstance: "box", noticeKind: connectorstest.KindLinked} {
		if got := argOf(told[0].notice, name); got != want {
			t.Errorf("the notice gives %v for %s, want %q", got, name, want)
		}
	}
}

func TestAReminderThatStaysIsRaisedOnceBesideTheOperator(t *testing.T) {
	family := familyReaching(t, []string{"one", "two"}, "two")
	family.reminders.Retain(connectors.ReminderKey{Instance: "box", NoticeID: "notice-1"}, refusedWithdrawal)
	for range 10 {
		family.RetryWithdrawals(t.Context())
	}
	raised := family.voice.raised
	if len(raised) != 1 || raised[0].session != "two" || raised[0].notice.Code != contracts.CodeConnectorWithdrawStuck || argOf(raised[0].notice, noticeInstance) != "box" {
		t.Fatalf("raised %+v, want one stuck reminder of box beside two", raised)
	}
}

func TestAStartRaisesWhatThePreviousRunLeftAndKeepsItsReminders(t *testing.T) {
	family := familyReaching(t, []string{"one"})
	key := connectors.ReminderKey{Instance: "box", NoticeID: "notice-1"}
	family.posts.undrawn = true
	family.posts.leftError = errors.New("the ledger is unreadable")
	family.posts.left = []LeftReminder{{Key: key, Withdraw: refusedWithdrawal}}
	NewFamilies([]*Family{family.Family}).WithdrawLeft(t.Context(), nil)
	if !family.reminders.Pending(key) {
		t.Fatal("the reminder that could not be taken back is not kept for a later try")
	}
	codes := make([]contracts.Code, 0, len(family.voice.raised))
	for _, raised := range family.voice.raised {
		if raised.session != "one" || argOf(raised.notice, noticeFamily) != testFamily {
			t.Errorf("raised %+v, want the family named beside one", raised)
		}
		codes = append(codes, raised.notice.Code)
	}
	if len(codes) != 2 || codes[0] != contracts.CodeOperatorPostUndrawn || codes[1] != contracts.CodeOperatorLedgerUnreadable {
		t.Fatalf("raised %v, want the undrawn post then the unreadable ledger", codes)
	}
}

func TestTheSessionsAreReadOnceTheNoticeIsKept(t *testing.T) {
	family := familyReaching(t, nil)
	reads := 0
	family.needs.Sessions = func() []string {
		reads++
		if len(family.voice.kept) != reads {
			t.Errorf("read %d of the sessions came before its notice was kept", reads)
		}
		return nil
	}
	family.raise(contracts.CodeOperatorLedgerUnreadable)
	family.reminderStuck("box")
	if reads != 2 || len(family.voice.raised) != 0 {
		t.Fatalf("%d reads raised %+v, want two reads and nothing told yet", reads, family.voice.raised)
	}
}
