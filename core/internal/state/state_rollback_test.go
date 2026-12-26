package state

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

func TestAddSessionRollsBackWhenTheWriteFails(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	must(t, s.AddSessionInSlot(Session{Name: "lead", ChannelID: "1"}, nil))
	s.write = failEveryWrite

	if err := s.AddSessionInSlot(Session{Name: "bob", ChannelID: "2"}, nil); !errors.Is(err, errInjectedSave) {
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
	must(t, s.SetHome(home.Ref{ID: "home", Type: "chat"}))
	s.write = failEveryWrite

	if err := s.SetHome(home.Ref{ID: "other", Type: "thread"}); !errors.Is(err, errInjectedSave) {
		t.Fatalf("SetHome = %v, want the save failure", err)
	}
	if want := (home.Ref{ID: "home", Type: "chat"}); s.Home != want {
		t.Fatalf("home after a failed save = %+v, want %+v", s.Home, want)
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

func newStateWithLead(t *testing.T) *State {
	t.Helper()
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	must(t, s.AddSessionInSlot(Session{Name: "lead", ChannelID: "1"}, nil))
	return s
}

func leadSession(t *testing.T, s *State) Session {
	t.Helper()
	sess, ok := s.FindSession("lead")
	if !ok {
		t.Fatal("lead session missing")
	}
	return sess
}

func TestSetPausedReasonRollsBackWhenTheWriteFails(t *testing.T) {
	s := newStateWithLead(t)
	must(t, s.SetPausedReason("lead", pause.Cost))
	s.write = failEveryWrite

	if err := s.SetPausedReason("lead", 0); !errors.Is(err, errInjectedSave) {
		t.Fatalf("SetPausedReason = %v, want the save failure", err)
	}
	if got := leadSession(t, s).PausedReason; got != pause.Cost {
		t.Fatalf("paused reason after a failed save = %v, want cost", got)
	}
}

func TestSetBudgetRollsBackWhenTheWriteFails(t *testing.T) {
	s := newStateWithLead(t)
	must(t, s.SetBudget("lead", 5, 100, 7, 200, pause.Cost))
	s.write = failEveryWrite

	if err := s.SetBudget("lead", 9, 900, 9, 900, 0); !errors.Is(err, errInjectedSave) {
		t.Fatalf("SetBudget = %v, want the save failure", err)
	}
	got := leadSession(t, s)
	if got.CostCap != 5 || got.TokenCap != 100 || got.CohortCostCap != 7 || got.CohortTokenCap != 200 || got.PausedReason != pause.Cost {
		t.Fatalf("budget after a failed save = %+v, want the caps of the last successful write", got)
	}
}

func TestSetCompactPercentRollsBackWhenTheWriteFails(t *testing.T) {
	s := newStateWithLead(t)
	percent := 70
	must(t, func() error { _, err := s.SetCompactPercent("lead", &percent); return err }())
	s.write = failEveryWrite

	if ok, err := s.SetCompactPercent("lead", nil); !ok || !errors.Is(err, errInjectedSave) {
		t.Fatalf("SetCompactPercent = (%v, %v), want the save failure", ok, err)
	}
	if got := leadSession(t, s).CompactPercent; got == nil || *got != 70 {
		t.Fatalf("compact percent after a failed save = %v, want 70", got)
	}
}

func TestSetArchivedRollsBackWhenTheWriteFails(t *testing.T) {
	s := newStateWithLead(t)
	s.write = failEveryWrite

	if err := s.SetArchived("lead", true); !errors.Is(err, errInjectedSave) {
		t.Fatalf("SetArchived = %v, want the save failure", err)
	}
	if leadSession(t, s).Archived {
		t.Fatal("the session is archived in memory although its save failed")
	}
}

func TestSetSessionApprovalsRollsBackWhenTheWriteFails(t *testing.T) {
	s := newStateWithLead(t)
	must(t, s.SetSessionApprovals("lead", "auto"))
	s.write = failEveryWrite

	if err := s.SetSessionApprovals("lead", "manual"); !errors.Is(err, errInjectedSave) {
		t.Fatalf("SetSessionApprovals = %v, want the save failure", err)
	}
	if got := leadSession(t, s).Approvals; got != "auto" {
		t.Fatalf("approvals after a failed save = %q, want auto", got)
	}
}

func TestSetSessionLanguageRollsBackWhenTheWriteFails(t *testing.T) {
	s := newStateWithLead(t)
	must(t, func() error { _, err := s.SetSessionLanguage("lead", "fr"); return err }())
	s.write = failEveryWrite

	if ok, err := s.SetSessionLanguage("lead", "en"); !ok || !errors.Is(err, errInjectedSave) {
		t.Fatalf("SetSessionLanguage = (%v, %v), want the save failure", ok, err)
	}
	if got := leadSession(t, s).Language; got != "fr" {
		t.Fatalf("language after a failed save = %q, want fr", got)
	}
}

func TestSaveKeepsTheNewStateWhenTheWriteSucceedsButTheCheckAfterItFails(t *testing.T) {
	var logs bytes.Buffer
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	s := NewState(path, Logger(slog.New(slog.NewTextHandler(&logs, nil))))
	must(t, s.SetHome(home.Ref{ID: "home", Type: "chat"}))
	t.Cleanup(func() {
		if err := os.Chmod(dir, 0o700); err != nil {
			t.Error(err)
		}
	})
	s.write = func(name string, data []byte, perm os.FileMode) error {
		if err := atomicfile.Write(name, data, perm); err != nil {
			return err
		}
		if err := os.Chmod(dir, 0o600); err != nil {
			return err
		}
		if _, err := os.Stat(name); err == nil {
			t.Fatal("the check after the write must fail here, or the test proves nothing")
		}
		return nil
	}

	if err := s.SetHome(home.Ref{ID: "other", Type: "chat"}); err != nil {
		t.Fatalf("SetHome = %v, want success: the snapshot was written", err)
	}
	if s.Home.ID != "other" {
		t.Fatalf("home in memory = %q, want other, the state on disk", s.Home.ID)
	}
	must(t, os.Chmod(dir, 0o700))
	raw, err := os.ReadFile(path)
	must(t, err)
	if !strings.Contains(string(raw), `"other"`) {
		t.Fatalf("state on disk = %s, want the new home", raw)
	}
	if !strings.Contains(logs.String(), "could not be checked") {
		t.Fatalf("logs = %q, want a warning that the snapshot could not be checked", logs.String())
	}
}
