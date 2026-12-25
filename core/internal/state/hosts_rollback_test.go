package state

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/fleet"
)

func seedHosts(s *State) error {
	for _, name := range []string{"build1", "build2", "build3"} {
		if err := s.AddHost(fleet.Host{Name: name}); err != nil {
			return err
		}
	}
	return nil
}

func TestHostMutationsRestoreMemoryWhenTheWriteFails(t *testing.T) {
	runRollbackCases(t, []rollbackCase{
		{
			name: "AddHost",
			seed: seedHosts,
			mutate: func(s *State) error {
				return s.AddHost(fleet.Host{Name: "build4", SSH: "build4.local"})
			},
		},
		{
			name: "UpdateHost",
			seed: seedHosts,
			mutate: func(s *State) error {
				_, err := s.UpdateHost("build1", func(h *fleet.Host) error {
					h.MaxSessions = 3
					return nil
				})
				return err
			},
		},
		{
			name: "RemoveHost",
			seed: seedHosts,
			mutate: func(s *State) error {
				_, err := s.RemoveHost("build2")
				return err
			},
		},
	})
}
