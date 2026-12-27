package sessionstore_test

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/inflight"
	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/session/presence"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
)

const (
	keptSession = "kept"
	awaySession = "away"
	buildHost   = "forge"
)

var (
	errRefusedProject = errors.New("the project is not on this machine")
	errHostAsleep     = errors.New("the machine does not answer")
	errFolderTaken    = errors.New("the folder is taken")
	errRoomShut       = errors.New("the room does not open")
)

type scriptedMachines struct {
	store   *state.State
	refusal error
	asleep  error
	asked   []string
}

func (m *scriptedMachines) CheckProject(host, project string) error {
	m.asked = append(m.asked, "project "+project+" on "+host)
	return m.refusal
}

func (m *scriptedMachines) Ready(_ context.Context, host string) (*state.HostSlot, error) {
	m.asked = append(m.asked, "ready "+host)
	if m.asleep != nil {
		return nil, m.asleep
	}
	return m.store.ReserveHostSlot(host, 0)
}

func presentSessions(t *testing.T) (*state.State, *scriptedMachines, sessionstore.Presence) {
	t.Helper()
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	recorded := []state.Session{
		{Name: keptSession, ChannelID: "chan-kept", Worktree: "/work/kept"},
		{Name: awaySession, ChannelID: "chan-away", Host: buildHost, Project: "app"},
	}
	for idx := range recorded {
		if err := store.AddSessionInSlot(recorded[idx], nil); err != nil {
			t.Fatal(err)
		}
	}
	machines := &scriptedMachines{store: store}
	return store, machines, sessionstore.Presence{
		Records:  sessionstore.Records{Store: store, Writes: inflight.NewWrites(0)},
		Machines: machines,
	}
}

func archive(t *testing.T, store *state.State, name string) {
	t.Helper()
	if err := store.SetArchived(name, true); err != nil {
		t.Fatal(err)
	}
}

func requireUnknown(t *testing.T, err error) {
	t.Helper()
	missing, ok := errors.AsType[*roster.NotFoundError](err)
	if !ok || missing.Name != "ghost" {
		t.Fatalf("an unrecorded session = %v, want a refusal that names it", err)
	}
}

func TestARecordedSessionIsPresentedAsItRuns(t *testing.T) {
	store, _, sessions := presentSessions(t)
	if err := store.SetPausedReason(keptSession, pause.Cost); err != nil {
		t.Fatal(err)
	}
	archive(t, store, keptSession)
	recorded, _ := store.FindSession(keptSession)
	sessions.Open = func(_ context.Context, opened state.Session) (presence.Room, error) {
		if opened.Name != keptSession || opened.Incarnation != recorded.Incarnation {
			t.Errorf("opened %q (%q), want the recorded session", opened.Name, opened.Incarnation)
		}
		return nil, errRoomShut
	}

	got, found := sessions.Find(keptSession)

	if !found || got.Name != keptSession || got.Incarnation != recorded.Incarnation || !got.Archived || got.Paused != pause.Cost {
		t.Fatalf("session = %+v (found %v), want what is recorded", got, found)
	}
	if got.Bridge != sessionstore.Supervised(recorded) {
		t.Errorf("bridge = %+v, want the recorded one", got.Bridge)
	}
	if _, err := got.Open(t.Context()); !errors.Is(err, errRoomShut) {
		t.Errorf("open = %v, want %v", err, errRoomShut)
	}
	if _, found := sessions.Find("ghost"); found {
		t.Error("an unrecorded session was found")
	}
}

func TestEveryRecordedSessionIsListed(t *testing.T) {
	_, _, sessions := presentSessions(t)
	var names []string
	for _, listed := range sessions.All() {
		names = append(names, listed.Name)
	}
	slices.Sort(names)
	if want := []string{awaySession, keptSession}; !slices.Equal(names, want) {
		t.Fatalf("sessions = %v, want %v", names, want)
	}
}

func TestASessionTakesUpAnotherConversation(t *testing.T) {
	store, _, sessions := presentSessions(t)
	if err := store.SetResumeToken(keptSession, "before"); err != nil {
		t.Fatal(err)
	}
	if err := store.SetInterruptedTurn(keptSession, "turn-1"); err != nil {
		t.Fatal(err)
	}
	sessions.Open = func(_ context.Context, opened state.Session) (presence.Room, error) {
		if opened.ResumeToken != "after" || opened.InterruptedTurn != "" {
			t.Errorf("opened on %q with turn %q, want the new conversation alone", opened.ResumeToken, opened.InterruptedTurn)
		}
		return nil, errRoomShut
	}

	moved, found := sessions.FindAt(keptSession, "after")
	if !found || moved.Bridge.ResumeToken != "after" {
		t.Fatalf("bridge resumes %q (found %v), want the new conversation", moved.Bridge.ResumeToken, found)
	}
	if _, err := moved.Open(t.Context()); !errors.Is(err, errRoomShut) {
		t.Fatalf("open = %v, want %v", err, errRoomShut)
	}
	if recorded, _ := store.FindSession(keptSession); recorded.ResumeToken != "before" || recorded.InterruptedTurn != "turn-1" {
		t.Fatalf("looking at a conversation recorded it: %q, %q", recorded.ResumeToken, recorded.InterruptedTurn)
	}
	if _, found := sessions.FindAt("ghost", "after"); found {
		t.Error("an unrecorded session was found")
	}

	if err := sessions.KeepConversation(keptSession, "after"); err != nil {
		t.Fatal(err)
	}
	if recorded, _ := store.FindSession(keptSession); recorded.ResumeToken != "after" || recorded.InterruptedTurn != "" {
		t.Fatalf("recorded %q with turn %q, want the new conversation alone", recorded.ResumeToken, recorded.InterruptedTurn)
	}
}

func TestAPauseIsHeldThenLifted(t *testing.T) {
	_, _, sessions := presentSessions(t)
	if err := sessions.Hold(keptSession, pause.WorkdirGone); err != nil {
		t.Fatal(err)
	}
	if held, _ := sessions.Find(keptSession); held.Paused != pause.WorkdirGone {
		t.Fatalf("paused = %v, want %v", held.Paused, pause.WorkdirGone)
	}
	if err := sessions.Lift(keptSession, pause.WorkdirGone); err != nil {
		t.Fatal(err)
	}
	var running pause.Reason
	if lifted, _ := sessions.Find(keptSession); lifted.Paused != running {
		t.Fatalf("paused = %v after the lift, want none", lifted.Paused)
	}
}

func TestAMissingFolderLeavesABudgetPauseItsReason(t *testing.T) {
	store, _, sessions := presentSessions(t)
	if err := store.SetPausedReason(keptSession, pause.Cost); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(string, pause.Reason) error{sessions.Hold, sessions.Lift} {
		if err := change(keptSession, pause.WorkdirGone); err != nil {
			t.Fatal(err)
		}
		if paused, _ := sessions.Find(keptSession); paused.Paused != pause.Cost {
			t.Fatalf("paused = %v, want the budget pause kept", paused.Paused)
		}
	}
}

func TestAFolderIsClaimedForTheRecordedSession(t *testing.T) {
	_, _, sessions := presentSessions(t)
	var claimed []string
	sessions.Claim = func(session lifecycle.Session) (func(), error) {
		claimed = append(claimed, session.Name+" "+session.Folder)
		return nil, errFolderTaken
	}
	if _, err := sessions.ClaimFolder(keptSession); !errors.Is(err, errFolderTaken) {
		t.Fatalf("claim = %v, want %v", err, errFolderTaken)
	}
	_, err := sessions.ClaimFolder("ghost")
	requireUnknown(t, err)
	if want := []string{"kept /work/kept"}; !slices.Equal(claimed, want) {
		t.Fatalf("claimed %v, want %v", claimed, want)
	}
}

func TestOnlyAnArchivedSessionOfAMachineWaitsForAPlace(t *testing.T) {
	store, machines, sessions := presentSessions(t)
	archive(t, store, keptSession)
	for _, name := range []string{keptSession, awaySession} {
		held, err := sessions.Reserve(t.Context(), name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		held.Release()
	}
	if len(machines.asked) != 0 {
		t.Fatalf("the machines were asked %v, want nothing", machines.asked)
	}
	_, err := sessions.Reserve(t.Context(), "ghost")
	requireUnknown(t, err)
}

func TestAnArchivedSessionComesBackOnThePlaceItReserved(t *testing.T) {
	store, machines, sessions := presentSessions(t)
	archive(t, store, awaySession)

	held, err := sessions.Reserve(t.Context(), awaySession)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"project app on forge", "ready forge"}; !slices.Equal(machines.asked, want) {
		t.Fatalf("the machines were asked %v, want %v", machines.asked, want)
	}
	if taken := store.HostTaken(buildHost); taken != 1 {
		t.Fatalf("places taken = %d, want the reserved one", taken)
	}
	if err := held.Reopen(); err != nil {
		t.Fatal(err)
	}
	held.Release()
	if back, _ := sessions.Find(awaySession); back.Archived {
		t.Error("the session is still archived")
	}
	if taken := store.HostTaken(buildHost); taken != 1 {
		t.Errorf("places taken = %d, want the one of the session", taken)
	}
}

func TestAPlaceGivenBackLeavesTheSessionArchived(t *testing.T) {
	store, _, sessions := presentSessions(t)
	archive(t, store, awaySession)
	held, err := sessions.Reserve(t.Context(), awaySession)
	if err != nil {
		t.Fatal(err)
	}
	held.Release()
	if taken := store.HostTaken(buildHost); taken != 0 {
		t.Errorf("places taken = %d, want none", taken)
	}
	if kept, _ := sessions.Find(awaySession); !kept.Archived {
		t.Error("the session is no longer archived")
	}
}

func TestAMachineThatRefusesKeepsTheSessionArchived(t *testing.T) {
	cases := map[string]struct {
		machines scriptedMachines
		want     error
		asked    int
	}{
		"project": {machines: scriptedMachines{refusal: errRefusedProject}, want: errRefusedProject, asked: 1},
		"asleep":  {machines: scriptedMachines{asleep: errHostAsleep}, want: errHostAsleep, asked: 2},
	}
	for name, refused := range cases {
		t.Run(name, func(t *testing.T) {
			store, _, sessions := presentSessions(t)
			archive(t, store, awaySession)
			machines := refused.machines
			machines.store = store
			sessions.Machines = &machines
			if _, err := sessions.Reserve(t.Context(), awaySession); !errors.Is(err, refused.want) {
				t.Fatalf("reserve = %v, want %v", err, refused.want)
			}
			if len(machines.asked) != refused.asked {
				t.Errorf("the machines were asked %v, want %d questions", machines.asked, refused.asked)
			}
			if kept, _ := sessions.Find(awaySession); !kept.Archived {
				t.Error("the session is no longer archived")
			}
		})
	}
}
