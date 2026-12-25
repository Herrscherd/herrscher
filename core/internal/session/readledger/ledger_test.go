package readledger

import (
	"fmt"
	"slices"
	"testing"
)

type save struct {
	cursor  string
	settled []string
}

func recording(stored, kept []string) (*Ledger, *[]save) {
	saves := &[]save{}
	return New(stored, kept, func(cursor string, settled []string) {
		*saves = append(*saves, save{cursor: cursor, settled: settled})
	}), saves
}

func lastSave(t *testing.T, saves *[]save) save {
	t.Helper()
	if len(*saves) == 0 {
		t.Fatal("nothing was saved")
	}
	return (*saves)[len(*saves)-1]
}

func TestTheCursorAdvancesOnlyThroughTheSettledPrefix(t *testing.T) {
	ledger, saves := recording(nil, nil)
	ledger.Begin("m5")
	first, second := ledger.Read("m6"), ledger.Read("m7")
	second.Settle()
	if got := lastSave(t, saves); got.cursor != "m5" || !slices.Equal(got.settled, []string{"m7"}) {
		t.Fatalf("save after the second message = %+v, want m5 with m7 settled ahead", got)
	}
	first.Settle()
	if got := lastSave(t, saves); got.cursor != "m7" || len(got.settled) != 0 {
		t.Fatalf("save after the first message = %+v, want m7 with nothing ahead", got)
	}
}

func TestAMessageSettledBeforeTheRestartComesBackSettled(t *testing.T) {
	ledger, saves := recording([]string{"m7"}, []string{"m7", "m8"})
	ledger.Begin("m5")
	open := ledger.Read("m6")
	if open.Settled() {
		t.Fatal("a message never settled came back settled")
	}
	for _, id := range []string{"m7", "m8"} {
		if !ledger.Read(id).Settled() {
			t.Fatalf("%s came back unsettled: the session would answer it twice", id)
		}
	}
	open.Settle()
	if got := lastSave(t, saves); got.cursor != "m8" || len(got.settled) != 0 {
		t.Fatalf("save = %+v, want m8 with nothing ahead", got)
	}
}

func TestCatchingUpForgetsTheSettledMessagesNoLongerShown(t *testing.T) {
	ledger, saves := recording([]string{"gone"}, nil)
	ledger.Begin("m5")
	ledger.CaughtUp()
	if got := lastSave(t, saves); got.cursor != "m5" || len(got.settled) != 0 {
		t.Fatalf("save = %+v, want m5 with nothing ahead", got)
	}
}

func TestARunOfBotMessagesBehindABlockedOneTakesASingleEntry(t *testing.T) {
	ledger, saves := recording(nil, nil)
	blocked := ledger.Read("h1")
	for index := range 50 {
		ledger.SettleBot(fmt.Sprintf("b%02d", index))
	}
	if got := len(ledger.pending); got != 2 {
		t.Fatalf("a blocked message held %d entries for 50 bot messages, want 2", got)
	}
	blocked.Settle()
	if got := lastSave(t, saves); got.cursor != "b49" || len(got.settled) != 0 {
		t.Fatalf("save after the prefix passed = %+v, want the last bot message with nothing ahead", got)
	}
}

func TestARetiredLedgerSavesNothingMore(t *testing.T) {
	ledger, saves := recording(nil, nil)
	entry := ledger.Read("m1")
	ledger.Retire()
	entry.Settle()
	ledger.SettleBot("b1")
	if len(*saves) != 0 {
		t.Fatalf("a retired ledger saved %+v, want nothing", *saves)
	}
}

func TestAMessageNoReadingFollowsIsSettledInSilence(t *testing.T) {
	var entry *Entry
	entry.Settle()
	if entry.Settled() || entry.MessageID() != "" {
		t.Fatalf("a message no reading follows = %q settled %t, want none", entry.MessageID(), entry.Settled())
	}
	loose := (&Ledger{}).Read("m1")
	loose.Settle()
	if !loose.Settled() {
		t.Fatal("a ledger that saves nothing forgot that its message is settled")
	}
}
