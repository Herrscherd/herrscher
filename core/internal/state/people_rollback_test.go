package state

import "testing"

func TestPeopleMutationsRestoreMemoryWhenTheWriteFails(t *testing.T) {
	runRollbackCases(t, []rollbackCase{
		{
			name: "AddPerson",
			seed: seedPeople,
			mutate: func(s *State) error {
				return s.AddPerson(Person{ID: "bob", Identities: []string{"bob-tg"}})
			},
		},
		{
			name: "LinkIdentities",
			seed: seedPeople,
			mutate: func(s *State) error {
				_, err := s.LinkIdentities("alice", []string{"alice-tg"})
				return err
			},
		},
	})
}
