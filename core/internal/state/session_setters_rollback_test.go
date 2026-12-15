package state

import "testing"

func seedPinnedLeads(s *State) error {
	for idx, name := range []string{"lead", "other", "third"} {
		if err := s.AddSessionInSlot(Session{Name: name, ChannelID: string(rune('1' + idx))}, nil); err != nil {
			return err
		}
	}
	return s.SetProjectPinned("lead", "old")
}

func TestSessionSetterMutationsRestoreMemoryWhenTheWriteFails(t *testing.T) {
	runRollbackCases(t, []rollbackCase{
		{
			name: "SetProjectPinnedNew",
			seed: seedPinnedLeads,
			mutate: func(s *State) error {
				return s.SetProjectPinned("other", "neublox")
			},
		},
		{
			name: "SetProjectPinnedChanged",
			seed: seedPinnedLeads,
			mutate: func(s *State) error {
				return s.SetProjectPinned("lead", "neublox")
			},
		},
	})
}
