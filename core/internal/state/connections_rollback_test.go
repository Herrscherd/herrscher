package state

import (
	"testing"
	"time"
)

func rollbackConnections() []string {
	return []string{"c1", "c2", "c3"}
}

func seedConnections(s *State) error {
	if err := seedPeople(s); err != nil {
		return err
	}
	for _, id := range rollbackConnections() {
		if err := s.AddDeclaredConnection(id, "git", "alice", false, liveIDs()); err != nil {
			return err
		}
	}
	touchedAt := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	for _, id := range rollbackConnections() {
		if err := s.TouchConnection(id, "git", map[string]bool{id: true}, touchedAt); err != nil {
			return err
		}
	}
	return nil
}

func seedConnectionsAndLead(s *State) error {
	if err := seedConnections(s); err != nil {
		return err
	}
	return seedLead(s)
}

func TestConnectionMutationsRestoreMemoryWhenTheWriteFails(t *testing.T) {
	runRollbackCases(t, []rollbackCase{
		{
			name: "SetDefaultConnection",
			seed: seedConnections,
			mutate: func(s *State) error {
				return s.SetDefaultConnection("c1", "git", liveIDs("c1"))
			},
		},
		{
			name: "AddDeclaredConnection",
			seed: seedConnections,
			mutate: func(s *State) error {
				return s.AddDeclaredConnection("c4", "git", "alice", true, liveIDs())
			},
		},
		{
			name: "RemoveDeclaredConnection",
			seed: seedConnections,
			mutate: func(s *State) error {
				return s.RemoveDeclaredConnection("c2")
			},
		},
		{
			name: "SetSessionConnection",
			seed: seedConnectionsAndLead,
			mutate: func(s *State) error {
				return s.SetSessionConnection("lead", "c1")
			},
		},
		{
			name: "TouchConnection",
			seed: seedConnections,
			mutate: func(s *State) error {
				return s.TouchConnection("c1", "git", map[string]bool{"c1": true}, time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC))
			},
		},
	})
}
