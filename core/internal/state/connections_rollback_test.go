package state

import (
	"testing"
	"time"
)

func seedDeclaredConnection(id string) func(*State) error {
	return func(s *State) error {
		if err := seedPeople(s); err != nil {
			return err
		}
		return s.AddDeclaredConnection(id, "git", "alice", false, liveIDs())
	}
}

func TestConnectionMutationsRestoreMemoryWhenTheWriteFails(t *testing.T) {
	runRollbackCases(t, []rollbackCase{
		{
			name: "SetDefaultConnection",
			seed: seedDeclaredConnection("c1"),
			mutate: func(s *State) error {
				return s.SetDefaultConnection("c1", "git", liveIDs("c1"))
			},
		},
		{
			name: "AddDeclaredConnection",
			seed: seedPeople,
			mutate: func(s *State) error {
				return s.AddDeclaredConnection("c2", "git", "alice", true, liveIDs("c2"))
			},
		},
		{
			name: "RemoveDeclaredConnection",
			seed: seedDeclaredConnection("c3"),
			mutate: func(s *State) error {
				return s.RemoveDeclaredConnection("c3")
			},
		},
		{
			name: "SetSessionConnection",
			seed: seedLead,
			mutate: func(s *State) error {
				return s.SetSessionConnection("lead", "c9")
			},
		},
		{
			name: "TouchConnection",
			seed: seedDeclaredConnection("c4"),
			mutate: func(s *State) error {
				return s.TouchConnection("c4", "git", map[string]bool{"c4": true}, time.Now())
			},
		},
	})
}
