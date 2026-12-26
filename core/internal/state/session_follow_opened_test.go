package state

import (
	"path/filepath"
	"testing"
)

const (
	openedFirst  = "2026-12-26T10:00:00Z"
	openedSecond = "2026-12-27T09:30:00Z"
)

func followedAlpha(t *testing.T, path string) *State {
	t.Helper()
	st := NewState(path)
	if err := st.AddSessionInSlot(Session{Name: "alpha"}, nil); err != nil {
		t.Fatal(err)
	}
	return st
}

func openedAtOf(t *testing.T, st *State, kind string) (string, bool) {
	t.Helper()
	sess, ok := st.FindSession("alpha")
	if !ok {
		t.Fatal("session alpha vanished")
	}
	at, present := sess.GatewayOpenedAt[kind]
	return at, present
}

func TestFollowRecordsTheInstantTheHostOpenedTheSalon(t *testing.T) {
	st := followedAlpha(t, filepath.Join(t.TempDir(), "state.json"))
	if _, err := st.FollowSessionGateway("alpha", "relay", followAll, "S1", openedFirst, false); err != nil {
		t.Fatal(err)
	}
	if at, ok := openedAtOf(t, st, "relay"); !ok || at != openedFirst {
		t.Fatalf("opening instant = %q/%t, want %q", at, ok, openedFirst)
	}
}

func TestAdoptedSalonHasNoOpeningInstant(t *testing.T) {
	st := followedAlpha(t, filepath.Join(t.TempDir(), "state.json"))
	if _, err := st.FollowSessionGateway("alpha", "relay", followAll, "S1", openedFirst, false); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AdoptSessionGateway("alpha", "relay", followAgreements, "S2"); err != nil {
		t.Fatal(err)
	}
	if at, ok := openedAtOf(t, st, "relay"); ok {
		t.Fatalf("adopted salon kept the opening instant %q, want none", at)
	}
}

func TestAFollowWithoutANewSalonKeepsTheInstant(t *testing.T) {
	st := followedAlpha(t, filepath.Join(t.TempDir(), "state.json"))
	if _, err := st.FollowSessionGateway("alpha", "relay", followAll, "S1", openedFirst, false); err != nil {
		t.Fatal(err)
	}
	if _, err := st.FollowSessionGateway("alpha", "relay", followAgreements, "", "", false); err != nil {
		t.Fatal(err)
	}
	if at, ok := openedAtOf(t, st, "relay"); !ok || at != openedFirst {
		t.Fatalf("opening instant after a level change = %q/%t, want %q", at, ok, openedFirst)
	}
}

func TestUnfollowThenFollowTakesANewInstant(t *testing.T) {
	st := followedAlpha(t, filepath.Join(t.TempDir(), "state.json"))
	if _, err := st.FollowSessionGateway("alpha", "relay", followAll, "S1", openedFirst, false); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UnfollowSessionGateway("alpha", "relay"); err != nil {
		t.Fatal(err)
	}
	if _, ok := openedAtOf(t, st, "relay"); ok {
		t.Fatal("unfollow kept the opening instant")
	}
	if _, err := st.FollowSessionGateway("alpha", "relay", followAll, "S2", openedSecond, false); err != nil {
		t.Fatal(err)
	}
	if at, ok := openedAtOf(t, st, "relay"); !ok || at != openedSecond {
		t.Fatalf("opening instant after a new follow = %q/%t, want %q", at, ok, openedSecond)
	}
}

func TestTransferKeepsOnlyTheInstantOfTheKeptGateway(t *testing.T) {
	st := followedAlpha(t, filepath.Join(t.TempDir(), "state.json"))
	if _, err := st.FollowSessionGateway("alpha", "relay", followAll, "S1", openedFirst, false); err != nil {
		t.Fatal(err)
	}
	if _, err := st.FollowSessionGateway("alpha", "chat", followAll, "S2", openedSecond, false); err != nil {
		t.Fatal(err)
	}
	if _, err := st.FollowSessionGateway("alpha", "chat", followAll, "S2", openedSecond, true); err != nil {
		t.Fatal(err)
	}
	if _, ok := openedAtOf(t, st, "relay"); ok {
		t.Fatal("transfer kept the instant of a gateway it released")
	}
	if at, ok := openedAtOf(t, st, "chat"); !ok || at != openedSecond {
		t.Fatalf("transfer lost the instant of the kept gateway: %q/%t", at, ok)
	}
}

func TestTheOpeningInstantSurvivesAReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st := followedAlpha(t, path)
	if _, err := st.FollowSessionGateway("alpha", "relay", followAll, "S1", openedFirst, false); err != nil {
		t.Fatal(err)
	}
	reloaded, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if at, ok := openedAtOf(t, reloaded, "relay"); !ok || at != openedFirst {
		t.Fatalf("opening instant after a reload = %q/%t, want %q", at, ok, openedFirst)
	}
}
