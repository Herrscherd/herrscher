package state

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/mcp"
)

func seedMCPServers(s *State) error {
	return s.AddMCPServers([]mcp.Record{
		{Name: "docs", Transport: "stdio", Command: "a"},
		{Name: "wiki", Transport: "stdio", Command: "b"},
		{Name: "code", Transport: "stdio", Command: "c"},
	})
}

func seedMCPServersAndLead(s *State) error {
	if err := seedMCPServers(s); err != nil {
		return err
	}
	return seedLead(s)
}

func seedPendingLeads(s *State) error {
	return s.MarkMCPPending([]string{"lead", "other", "third"})
}

func TestMCPUseMutationsRestoreMemoryWhenTheWriteFails(t *testing.T) {
	runRollbackCases(t, []rollbackCase{
		{
			name: "AddMCPServers",
			seed: seedMCPServers,
			mutate: func(s *State) error {
				return s.AddMCPServers([]mcp.Record{{Name: "search", Transport: "stdio", Command: "d"}})
			},
		},
		{
			name: "RemoveMCPServer",
			seed: seedMCPServers,
			mutate: func(s *State) error {
				_, err := s.RemoveMCPServer("wiki")
				return err
			},
		},
		{
			name: "SetMCPAgentUse",
			seed: seedMCPServers,
			mutate: func(s *State) error {
				return s.SetMCPAgentUse("agent", "docs", true)
			},
		},
		{
			name: "SetMCPDefaultUse",
			seed: seedMCPServers,
			mutate: func(s *State) error {
				return s.SetMCPDefaultUse("docs", true)
			},
		},
		{
			name: "SetSessionMCPCut",
			seed: seedMCPServersAndLead,
			mutate: func(s *State) error {
				return s.SetSessionMCPCut("lead", "docs", true)
			},
		},
		{
			name: "MarkMCPPending",
			seed: seedPendingLeads,
			mutate: func(s *State) error {
				return s.MarkMCPPending([]string{"fourth"})
			},
		},
		{
			name: "ClearMCPPending",
			seed: seedPendingLeads,
			mutate: func(s *State) error {
				return s.ClearMCPPending()
			},
		},
	})
}
