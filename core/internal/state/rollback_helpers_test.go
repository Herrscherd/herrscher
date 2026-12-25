package state

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/organisation"
)

func readOnlyStore(t *testing.T, seed func(*State) error) *State {
	t.Helper()
	dir := t.TempDir()
	s := NewState(filepath.Join(dir, "state.json"))
	if err := seed(s); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(dir, 0o700); err != nil {
			t.Error(err)
		}
	})
	if probe, err := os.Create(filepath.Join(dir, "probe")); err == nil {
		if err := probe.Close(); err != nil {
			t.Error(err)
		}
		t.Fatal("the directory still accepts writes after chmod 0500: the save cannot fail here, run the test without root")
	}
	return s
}

func stateJSON(t *testing.T, s *State) string {
	t.Helper()
	buf, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	return string(buf)
}

type rollbackCase struct {
	name   string
	seed   func(*State) error
	mutate func(*State) error
}

func seedPeople(s *State) error { return s.AddPerson(organisation.Person{ID: "alice"}) }

func seedLead(s *State) error { return s.AddSessionInSlot(Session{Name: "lead", ChannelID: "1"}, nil) }

func liveIDs(ids ...string) func() (map[string]bool, error) {
	return func() (map[string]bool, error) {
		live := make(map[string]bool, len(ids))
		for _, id := range ids {
			live[id] = true
		}
		return live, nil
	}
}

func runRollbackCases(t *testing.T, cases []rollbackCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := readOnlyStore(t, tc.seed)
			before := stateJSON(t, s)
			err := tc.mutate(s)
			if err == nil {
				t.Fatal("the mutation succeeded although its save could not be written")
			}
			if !errors.Is(err, fs.ErrPermission) {
				t.Fatalf("the mutation failed for another reason than the refused write: %v", err)
			}
			if after := stateJSON(t, s); after != before {
				t.Fatalf("memory after a failed save differs from before the call:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}
