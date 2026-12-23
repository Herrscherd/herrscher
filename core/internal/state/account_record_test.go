package state

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestAccountChangeRefusesASessionThatChangedSinceItWasRead(t *testing.T) {
	stale := []struct {
		name string
		read AccountRecord
	}{
		{"host moved", AccountRecord{Host: "other", Account: "perso", ResumeToken: "old"}},
		{"account changed", AccountRecord{Host: "box", Account: "pro", ResumeToken: "old"}},
		{"token rotated", AccountRecord{Host: "box", Account: "perso", ResumeToken: "newer"}},
	}
	for _, tc := range stale {
		t.Run(tc.name, func(t *testing.T) {
			st := NewState(filepath.Join(t.TempDir(), "state.json"))
			st.Sessions = append(st.Sessions, Session{Name: "alpha", Vendor: "banyan", Host: "box", Account: "perso", ResumeToken: "old"})

			found, err := st.SetAccountCarried("alpha", tc.read, "pro", "carried")
			if !errors.Is(err, ErrAccountChanged) || !found {
				t.Fatalf("SetAccountCarried = %v, %v; want ErrAccountChanged on a found session", found, err)
			}
			if _, err := st.SetAccount("alpha", tc.read, "pro", false); !errors.Is(err, ErrAccountChanged) {
				t.Fatalf("SetAccount err = %v, want ErrAccountChanged", err)
			}
			if sess := st.Sessions[0]; sess.Account != "perso" || sess.ResumeToken != "old" {
				t.Fatalf("a refused change must leave the session as it was: %+v", sess)
			}
		})
	}
}

func TestSetMovedSessionMakesTheRunDirectoryTheWorktree(t *testing.T) {
	st := NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(Session{Name: "alpha", Worktree: "/wt/origin", Dir: "/wt/origin/sub", ResumeToken: "tok"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.SetMovedSession("alpha", "spare", "/wt/destination", "tok"); err != nil {
		t.Fatal(err)
	}
	moved, _ := st.FindSession("alpha")
	if moved.Dir != "/wt/destination" || moved.RemoteDir() != "/wt/destination" {
		t.Fatalf("Dir = %q, RemoteDir = %q; want the destination worktree for both", moved.Dir, moved.RemoteDir())
	}
}
