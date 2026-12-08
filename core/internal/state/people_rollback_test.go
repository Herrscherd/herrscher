package state

import "testing"

func seedPeopleTrio(s *State) error {
	for _, id := range []string{"alice", "bob", "carol"} {
		if err := s.AddPerson(Person{ID: id}); err != nil {
			return err
		}
	}
	return nil
}

func TestPeopleMutationsRestoreMemoryWhenTheWriteFails(t *testing.T) {
	runRollbackCases(t, []rollbackCase{
		{
			name: "AddPerson",
			seed: seedPeopleTrio,
			mutate: func(s *State) error {
				return s.AddPerson(Person{ID: "dave", Identities: []string{"dave-tg"}})
			},
		},
		{
			name: "LinkIdentities",
			seed: seedPeopleTrio,
			mutate: func(s *State) error {
				_, err := s.LinkIdentities("alice", []string{"alice-tg"})
				return err
			},
		},
	})
}
