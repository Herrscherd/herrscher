package state

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRemoveSessionStaysInPlaceWhenTheWriteFails(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	s := NewState(path)
	if err := s.AddSessionInSlot(Session{Name: "kept", ChannelID: "1"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.AddSessionInSlot(Session{Name: "other", ChannelID: "2"}, nil); err != nil {
		t.Fatal(err)
	}
	told := 0
	s.OnSessionRemoved(func(string) { told++ })
	makeDirUnwritable(t, dir)

	if _, err := s.RemoveSession("kept"); err == nil {
		t.Fatal("RemoveSession must return the write failure")
	}
	if _, ok := s.FindSession("kept"); !ok {
		t.Fatal("the session left memory although its removal was not saved")
	}
	if names := sessionNames(s); len(names) != 2 || names[0] != "kept" || names[1] != "other" {
		t.Fatalf("sessions after a failed removal = %v, want [kept other] in their order", names)
	}
	if told != 0 {
		t.Fatalf("observers told %d times about a session that is still there", told)
	}

	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"kept"`) {
		t.Fatalf("the state file lost the session after the retried save: %s", data)
	}
}

func makeDirUnwritable(t *testing.T, dir string) {
	t.Helper()
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(dir, 0o700); err != nil {
			t.Errorf("restore %s: %v", dir, err)
		}
	})
	if err := os.WriteFile(filepath.Join(dir, "probe"), nil, 0o600); err == nil {
		t.Fatal("the directory is still writable (root?): the write cannot fail")
	}
}

func sessionNames(s *State) []string {
	var names []string
	sessions := s.SnapshotSessions()
	for idx := range sessions {
		names = append(names, sessions[idx].Name)
	}
	return names
}
