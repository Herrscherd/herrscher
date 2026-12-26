package state

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/transcripts"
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
				_, err := s.RemoveSessionRecordingClosedAgent("inventaire", ClosedAgent{Name: "inventaire", Status: transcripts.OutcomeReplied})
				return err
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
		if _, err := s.RemoveSessionRecordingClosedAgent(name, ClosedAgent{Name: name, Status: transcripts.OutcomeReplied}); err != nil {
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

func closeSubagentWithArchive(t *testing.T, s *State, name string) []string {
	t.Helper()
	if err := s.AddSessionInSlot(Session{Name: name, Parent: "lead", ChannelID: "c-" + name}, nil); err != nil {
		t.Fatal(err)
	}
	released, err := s.RemoveSessionRecordingClosedAgent(name, ClosedAgent{Name: name, Status: transcripts.OutcomeReplied, Transcript: name + ".closed-1"})
	if err != nil {
		t.Fatal(err)
	}
	return released
}

func TestClosingAnAgentBeyondTheLimitReleasesTheArchiveOfTheDroppedOne(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := s.AddSessionInSlot(Session{Name: "lead", ChannelID: "1"}, nil); err != nil {
		t.Fatal(err)
	}
	for idx := range ClosedAgentsLimit {
		if released := closeSubagentWithArchive(t, s, fmt.Sprintf("agent-%02d", idx)); len(released) != 0 {
			t.Fatalf("closing agent-%02d released %v, want nothing while the list has room", idx, released)
		}
	}
	released := closeSubagentWithArchive(t, s, "agent-extra")
	if want := []string{"agent-00.closed-1"}; !slices.Equal(released, want) {
		t.Fatalf("released = %v, want %v", released, want)
	}
}

func TestRemovingAParentReleasesTheArchivesOfItsClosedSubagents(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := s.AddSessionInSlot(Session{Name: "lead", ChannelID: "1"}, nil); err != nil {
		t.Fatal(err)
	}
	closeSubagentWithArchive(t, s, "inventaire")
	released, err := s.RemoveSession("lead")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"inventaire.closed-1"}; !slices.Equal(released, want) {
		t.Fatalf("released = %v, want %v", released, want)
	}
}

func TestClosingAnAgentWithoutLiveParentReleasesItsOwnArchive(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := s.AddSessionInSlot(Session{Name: "orphan", Parent: "gone", ChannelID: "1"}, nil); err != nil {
		t.Fatal(err)
	}
	released, err := s.RemoveSessionRecordingClosedAgent("orphan", ClosedAgent{Name: "orphan", Status: transcripts.OutcomeReplied, Transcript: "orphan.closed-1"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"orphan.closed-1"}; !slices.Equal(released, want) {
		t.Fatalf("released = %v, want %v", released, want)
	}
}

func TestFailedSaveReleasesNoArchive(t *testing.T) {
	s := readOnlyStore(t, func(s *State) error {
		if err := seedLeadWithSubagent(s); err != nil {
			return err
		}
		_, err := s.RemoveSessionRecordingClosedAgent("inventaire", ClosedAgent{Name: "inventaire", Status: transcripts.OutcomeReplied, Transcript: "inventaire.closed-1"})
		return err
	})
	released, err := s.RemoveSession("lead")
	if !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("err = %v, want the refused write", err)
	}
	if released != nil {
		t.Fatalf("released = %v after a failed save, want nothing", released)
	}
}

func TestPreviousAgentsTotalCountsEveryClosedAgentPastTheLimit(t *testing.T) {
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
		if _, err := s.RemoveSessionRecordingClosedAgent(name, ClosedAgent{Name: name, Status: transcripts.OutcomeReplied}); err != nil {
			t.Fatal(err)
		}
	}
	lead, _ := s.FindSession("lead")
	if lead.PreviousAgentsTotal != total {
		t.Fatalf("previous agents total = %d, want %d", lead.PreviousAgentsTotal, total)
	}
}
