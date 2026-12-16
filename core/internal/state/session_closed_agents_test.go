package state

import (
	"fmt"
	"path/filepath"
	"testing"
)

func seedLeadWithSubagent(s *State) error {
	if err := seedLead(s); err != nil {
		return err
	}
	return s.AddSessionInSlot(Session{Name: "inventaire", Parent: "lead", ChannelID: "2"}, nil)
}

func TestRemoveSessionRecordingClosedAgentRestoresBothWhenTheWriteFails(t *testing.T) {
	runRollbackCases(t, []rollbackCase{
		{
			name: "RemoveSessionRecordingClosedAgent",
			seed: seedLeadWithSubagent,
			mutate: func(s *State) error {
				return s.RemoveSessionRecordingClosedAgent("inventaire", ClosedAgent{Name: "inventaire", Status: AgentReplied})
			},
		},
	})
}

func TestRemoveSessionRecordingClosedAgentKeepsTheNewestAgentsOnly(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := s.AddSessionInSlot(Session{Name: "lead", ChannelID: "1"}, nil); err != nil {
		t.Fatal(err)
	}
	total := ClosedAgentsLimit + 3
	for idx := range total {
		name := fmt.Sprintf("agent-%02d", idx)
		if err := s.AddSessionInSlot(Session{Name: name, Parent: "lead", ChannelID: fmt.Sprintf("c%02d", idx)}, nil); err != nil {
			t.Fatal(err)
		}
		if err := s.RemoveSessionRecordingClosedAgent(name, ClosedAgent{Name: name, Status: AgentReplied}); err != nil {
			t.Fatal(err)
		}
	}
	lead, ok := s.FindSession("lead")
	if !ok {
		t.Fatal("the parent disappeared")
	}
	if len(lead.ClosedAgents) != ClosedAgentsLimit {
		t.Fatalf("kept %d closed agents, want %d", len(lead.ClosedAgents), ClosedAgentsLimit)
	}
	if first := lead.ClosedAgents[0].Name; first != fmt.Sprintf("agent-%02d", 3) {
		t.Fatalf("oldest kept = %q, want agent-03", first)
	}
	if last := lead.ClosedAgents[len(lead.ClosedAgents)-1].Name; last != fmt.Sprintf("agent-%02d", total-1) {
		t.Fatalf("newest kept = %q, want the last closed", last)
	}
	for idx := range total {
		if _, present := s.FindSession(fmt.Sprintf("agent-%02d", idx)); present {
			t.Fatalf("agent-%02d stayed after its close", idx)
		}
	}
}
