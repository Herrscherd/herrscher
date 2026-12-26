package state

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

func readCursorFixture(t *testing.T) (*State, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	must(t, s.AddSessionInSlot(Session{
		Name:      "alpha",
		ChannelID: "HOME",
		Gateways:  []string{"chat", "relay"},
		Salons:    map[string]string{"chat": "C1", "relay": "R1"},
	}, nil))
	return s, path
}

func mustSetCursor(t *testing.T, s *State, gateway, channel, message string) {
	t.Helper()
	if ok, err := s.SetReadCursor("alpha", gateway, channel, message); err != nil || !ok {
		t.Fatalf("SetReadCursor(%s, %s, %s) = %v, %v, want written", gateway, channel, message, ok, err)
	}
}

func cursorsOf(t *testing.T, s *State) []ReadCursor {
	t.Helper()
	sess, ok := s.FindSession("alpha")
	if !ok {
		t.Fatal("session alpha is missing")
	}
	return sess.ReadCursors
}

func TestReadCursorsSurviveAReload(t *testing.T) {
	s, path := readCursorFixture(t)
	mustSetCursor(t, s, "chat", "C1", "m5")
	mustSetCursor(t, s, "relay", "R1", "m9")
	reloaded, err := LoadState(path)
	must(t, err)
	for gateway, want := range map[string]struct{ channel, message string }{"chat": {"C1", "m5"}, "relay": {"R1", "m9"}} {
		got, ok := reloaded.ReadCursor("alpha", gateway, want.channel)
		if !ok || got != want.message {
			t.Fatalf("after reload, %s cursor = %q (found %v), want %q", gateway, got, ok, want.message)
		}
	}
}

func TestSetReadCursorReplacesTheMessageOfTheSameChannel(t *testing.T) {
	s, _ := readCursorFixture(t)
	mustSetCursor(t, s, "chat", "C1", "m5")
	mustSetCursor(t, s, "chat", "C1", "m6")
	if got := cursorsOf(t, s); len(got) != 1 || got[0].Message != "m6" {
		t.Fatalf("cursors = %+v, want one cursor on m6", got)
	}
}

func TestUnfollowRemovesTheReadCursorOfTheGateway(t *testing.T) {
	s, _ := readCursorFixture(t)
	mustSetCursor(t, s, "chat", "C1", "m5")
	mustSetCursor(t, s, "relay", "R1", "m9")
	if _, err := s.UnfollowSessionGateway("alpha", "chat"); err != nil {
		t.Fatal(err)
	}
	got := cursorsOf(t, s)
	if len(got) != 1 || got[0].Gateway != "relay" || got[0].Message != "m9" {
		t.Fatalf("after unfollow of chat, cursors = %+v, want only the relay cursor", got)
	}
}

func TestTransferRemovesTheReadCursorsOfTheGatewaysItReplaces(t *testing.T) {
	s, _ := readCursorFixture(t)
	mustSetCursor(t, s, "chat", "C1", "m5")
	mustSetCursor(t, s, "relay", "R1", "m9")
	if _, err := s.FollowSessionGateway("alpha", "relay", "all", "", "", true); err != nil {
		t.Fatal(err)
	}
	got := cursorsOf(t, s)
	if len(got) != 1 || got[0].Gateway != "relay" || got[0].Message != "m9" {
		t.Fatalf("after transfer to relay, cursors = %+v, want only the relay cursor", got)
	}
}

func TestAChangedSalonRemovesTheCursorOfTheOldSalon(t *testing.T) {
	s, _ := readCursorFixture(t)
	mustSetCursor(t, s, "chat", "C1", "m5")
	if _, err := s.FollowSessionGateway("alpha", "chat", "all", "C2", "", false); err != nil {
		t.Fatal(err)
	}
	if got := cursorsOf(t, s); len(got) != 0 {
		t.Fatalf("after the salon of chat moved to C2, cursors = %+v, want none", got)
	}
	if _, ok := s.ReadCursor("alpha", "chat", "C2"); ok {
		t.Fatal("the new salon C2 has a cursor before anything was read there, want none")
	}
}

func TestSetReadCursorRefusesAChannelNoBoundGatewayReads(t *testing.T) {
	s, _ := readCursorFixture(t)
	for _, tc := range []struct {
		name, gateway, channel string
	}{
		{"a channel that is not the salon", "chat", "OTHER"},
		{"an unbound gateway", "chat-b", "C1"},
		{"an empty channel", "chat", ""},
	} {
		ok, err := s.SetReadCursor("alpha", tc.gateway, tc.channel, "m1")
		if err != nil || ok {
			t.Fatalf("%s: SetReadCursor = %v, %v, want refused without error", tc.name, ok, err)
		}
	}
	if got := cursorsOf(t, s); len(got) != 0 {
		t.Fatalf("refused writes left cursors %+v, want none", got)
	}
}

func TestSetReadCursorRefusesAReleasedSalon(t *testing.T) {
	s, _ := readCursorFixture(t)
	if _, err := s.UnfollowSessionGateway("alpha", "chat"); err != nil {
		t.Fatal(err)
	}
	ok, err := s.SetReadCursor("alpha", "chat", "C1", "late")
	if err != nil || ok {
		t.Fatalf("a poll still in flight wrote a cursor for the released salon: %v, %v, want refused", ok, err)
	}
	if _, found := s.ReadCursor("alpha", "chat", "C1"); found {
		t.Fatal("the released salon kept a cursor")
	}
}

func TestHomeChannelCursorIsKeptForAGatewayWithoutSalon(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	must(t, s.AddSessionInSlot(Session{Name: "alpha", ChannelID: "HOME", Gateways: []string{"chat"}}, nil))
	if ok, err := s.SetReadCursor("alpha", "chat", "HOME", "h4"); err != nil || !ok {
		t.Fatalf("the home channel of a gateway without salon was refused: %v, %v", ok, err)
	}
	ok, err := s.SetReadCursor("alpha", "chat", "C1", "x")
	if err != nil {
		t.Fatalf("writing a channel other than the home channel failed: %v", err)
	}
	if ok {
		t.Fatal("a channel other than the home channel was accepted for a gateway without salon")
	}
}

func TestSetReadCursorRevertsWhenTheStateCannotBeSaved(t *testing.T) {
	s, path := readCursorFixture(t)
	mustSetCursor(t, s, "chat", "C1", "m5")
	s.write = func(string, []byte, os.FileMode) error { return errInjectedSave }
	ok, err := s.SetReadCursor("alpha", "chat", "C1", "m6")
	if !errors.Is(err, errInjectedSave) || !ok {
		t.Fatalf("SetReadCursor = %v, %v, want the save failure", ok, err)
	}
	if got, _ := s.ReadCursor("alpha", "chat", "C1"); got != "m5" {
		t.Fatalf("memory cursor = %q after a refused write, want m5 restored", got)
	}
	s.write = atomicfile.Write
	reloaded, err := LoadState(path)
	must(t, err)
	if got, _ := reloaded.ReadCursor("alpha", "chat", "C1"); got != "m5" {
		t.Fatalf("disk cursor = %q after a refused write, want m5", got)
	}
}

func TestAFailedCursorWriteOnANewChannelLeavesNoCursor(t *testing.T) {
	s, _ := readCursorFixture(t)
	s.write = func(string, []byte, os.FileMode) error { return errInjectedSave }
	if _, err := s.SetReadCursor("alpha", "relay", "R1", "m1"); !errors.Is(err, errInjectedSave) {
		t.Fatalf("SetReadCursor error = %v, want the save failure", err)
	}
	if got := cursorsOf(t, s); slices.ContainsFunc(got, func(c ReadCursor) bool { return c.Gateway == "relay" }) {
		t.Fatalf("cursors = %+v after a refused write, want none for relay", got)
	}
}

func TestArchivingClearsTheReadCursorsSoAResumeReadsNothingOfThePeriod(t *testing.T) {
	s, _ := readCursorFixture(t)
	mustSetCursor(t, s, "chat", "C1", "m5")
	must(t, s.SetArchived("alpha", true))
	if got, ok := s.ReadCursor("alpha", "chat", "C1"); ok {
		t.Fatalf("archived session kept cursor %q", got)
	}
	if ok, err := s.SetReadCursor("alpha", "chat", "C1", "m9"); err != nil || ok {
		t.Fatalf("SetReadCursor on an archived session = %v, %v, want refused without a write", ok, err)
	}
	must(t, s.SetArchived("alpha", false))
	if got, ok := s.ReadCursor("alpha", "chat", "C1"); ok {
		t.Fatalf("resumed session kept the cursor %q of the archived period", got)
	}
}

func TestAFailedArchiveKeepsTheReadCursors(t *testing.T) {
	s, _ := readCursorFixture(t)
	mustSetCursor(t, s, "chat", "C1", "m5")
	s.write = func(string, []byte, os.FileMode) error { return errInjectedSave }
	if err := s.SetArchived("alpha", true); !errors.Is(err, errInjectedSave) {
		t.Fatalf("SetArchived = %v, want the save failure", err)
	}
	if got, _ := s.ReadCursor("alpha", "chat", "C1"); got != "m5" {
		t.Fatalf("cursor = %q after a refused archive, want m5 restored", got)
	}
	if archived := s.SnapshotSessions()[0].Archived; archived {
		t.Fatal("the session is archived in memory after a refused archive")
	}
}
