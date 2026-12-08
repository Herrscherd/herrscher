package state

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/atomicfile"
)

func TestAddSessionRollsBackWhenTheWriteFails(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	must(t, s.AddSession(Session{Name: "lead", ChannelID: "1"}))
	s.write = failEveryWrite

	if err := s.AddSession(Session{Name: "bob", ChannelID: "2"}); !errors.Is(err, errInjectedSave) {
		t.Fatalf("AddSession = %v, want the save failure", err)
	}
	if _, ok := s.FindSession("bob"); ok {
		t.Fatal("the session is in memory although its save failed")
	}
	if got := s.SnapshotSessions(); len(got) != 1 || got[0].Name != "lead" {
		t.Fatalf("sessions after a failed add = %+v, want only lead", got)
	}
}

func TestAddSessionInSlotGivesTheSlotBackWhenTheWriteFails(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	slot, err := s.ReserveHostSlot("build1", 0)
	must(t, err)
	s.write = failEveryWrite

	if err := s.AddSessionInSlot(Session{Name: "run-a", Host: "build1"}, slot); !errors.Is(err, errInjectedSave) {
		t.Fatalf("AddSessionInSlot = %v, want the save failure", err)
	}
	if _, ok := s.FindSession("run-a"); ok {
		t.Fatal("the session is in memory although its save failed")
	}
	if got := s.HostTaken("build1"); got != 0 {
		t.Fatalf("HostTaken after a failed add = %d, want the refused record's place given back", got)
	}
}

func TestSetHomeRollsBackWhenTheWriteFails(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	must(t, s.SetHome(HomeRef{ID: "home", Type: "chat"}))
	s.write = failEveryWrite

	if err := s.SetHome(HomeRef{ID: "other", Type: "chat"}); !errors.Is(err, errInjectedSave) {
		t.Fatalf("SetHome = %v, want the save failure", err)
	}
	if s.Home.ID != "home" {
		t.Fatalf("home = %q after a failed save, want home", s.Home.ID)
	}
}

func TestSetWorkspaceRollsBackWhenTheWriteFails(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	must(t, s.SetWorkspace("/ws"))
	s.write = failEveryWrite

	if err := s.SetWorkspace("/other"); !errors.Is(err, errInjectedSave) {
		t.Fatalf("SetWorkspace = %v, want the save failure", err)
	}
	if got := s.WorkspaceRoot(); got != "/ws" {
		t.Fatalf("workspace after a failed save = %q, want /ws", got)
	}
}

func TestSetSourceRollsBackWhenTheWriteFails(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	must(t, s.SetSource("/src"))
	s.write = failEveryWrite

	if err := s.SetSource("/other"); !errors.Is(err, errInjectedSave) {
		t.Fatalf("SetSource = %v, want the save failure", err)
	}
	if got := s.SourceDir(); got != "/src" {
		t.Fatalf("source after a failed save = %q, want /src", got)
	}
}

func TestSetOperatorLangRollsBackWhenTheWriteFails(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	must(t, s.SetOperatorLang("fr"))
	s.write = failEveryWrite

	if err := s.SetOperatorLang("en"); !errors.Is(err, errInjectedSave) {
		t.Fatalf("SetOperatorLang = %v, want the save failure", err)
	}
	if s.OperatorLang != "fr" {
		t.Fatalf("operator lang after a failed save = %q, want fr", s.OperatorLang)
	}
}

func TestSetStatusMessageIDRollsBackWhenTheWriteFails(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	must(t, s.SetStatusMessageID("m1"))
	s.write = failEveryWrite

	if err := s.SetStatusMessageID("m2"); !errors.Is(err, errInjectedSave) {
		t.Fatalf("SetStatusMessageID = %v, want the save failure", err)
	}
	if s.StatusMessageID != "m1" {
		t.Fatalf("status message after a failed save = %q, want m1", s.StatusMessageID)
	}
}

func TestSetInstanceIDRollsBackSoTheIdStaysOpenWhenTheWriteFails(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	s.write = failEveryWrite

	if err := s.SetInstanceID("i1"); !errors.Is(err, errInjectedSave) {
		t.Fatalf("SetInstanceID = %v, want the save failure", err)
	}
	if s.InstanceID != "" {
		t.Fatalf("instance id after a failed save = %q, want none", s.InstanceID)
	}
	s.write = atomicfile.Write
	must(t, s.SetInstanceID("i2"))
	if s.InstanceID != "i2" {
		t.Fatalf("instance id = %q, want i2 once a save succeeds", s.InstanceID)
	}
}
