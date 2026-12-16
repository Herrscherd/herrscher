package state

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSessionBaseSurvivesReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st := NewState(path)
	if err := st.AddSessionInSlot(Session{Name: "alpha", ChannelID: "chan-alpha", Base: "feat"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.Save(); err != nil {
		t.Fatal(err)
	}

	loaded, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	sess, ok := loaded.FindSession("alpha")
	if !ok || sess.Base != "feat" {
		t.Fatalf("base lost on reload: %+v", sess)
	}
}

func TestSessionWithoutBaseWritesNoBaseKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st := NewState(path)
	if err := st.AddSessionInSlot(Session{Name: "old", ChannelID: "chan-old"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.Save(); err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"base":`) {
		t.Fatalf("state written without a base still carries a base key: %s", raw)
	}
	loaded, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	sess, ok := loaded.FindSession("old")
	if !ok || sess.Base != "" {
		t.Fatalf("session without base loaded with base %q", sess.Base)
	}
}

func TestSetMovedSessionKeepsRecordedBase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st := NewState(path)
	if err := st.AddSessionInSlot(Session{Name: "alpha", ChannelID: "chan-alpha", Base: "feat"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.SetMovedSession("alpha", "remote-host", "/srv/work/alpha", "token"); err != nil {
		t.Fatal(err)
	}
	sess, ok := st.FindSession("alpha")
	if !ok || sess.Base != "feat" || sess.Host != "remote-host" {
		t.Fatalf("move dropped the base or did not move: %+v", sess)
	}
}
