package state

import "testing"

func seedMCPServer(s *State) error {
	return s.AddMCPServers([]MCPServer{{Name: "docs", Transport: "stdio", Command: "a"}})
}

func seedMCPServerAndLead(s *State) error {
	if err := seedMCPServer(s); err != nil {
		return err
	}
	return seedLead(s)
}

func seedPendingLead(s *State) error {
	return s.MarkMCPPending([]string{"lead"})
}

func TestMCPUseMutationsRestoreMemoryWhenTheWriteFails(t *testing.T) {
	runRollbackCases(t, []rollbackCase{
		{
			name: "SetMCPAgentUse",
			seed: seedMCPServer,
			mutate: func(s *State) error {
				return s.SetMCPAgentUse("agent", "docs", true)
			},
		},
		{
			name: "SetMCPDefaultUse",
			seed: seedMCPServer,
			mutate: func(s *State) error {
				return s.SetMCPDefaultUse("docs", true)
			},
		},
		{
			name: "SetSessionMCPCut",
			seed: seedMCPServerAndLead,
			mutate: func(s *State) error {
				return s.SetSessionMCPCut("lead", "docs", true)
			},
		},
		{
			name: "MarkMCPPending",
			seed: noSeed,
			mutate: func(s *State) error {
				return s.MarkMCPPending([]string{"lead"})
			},
		},
		{
			name: "ClearMCPPending",
			seed: seedPendingLead,
			mutate: func(s *State) error {
				return s.ClearMCPPending()
			},
		},
	})
}
