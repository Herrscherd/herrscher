package state

import (
	"maps"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/localreview"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/schedule"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
)

func seedAgentNames(s *State) error {
	if err := s.AddMCPServers([]mcp.Record{{Name: "docs", Transport: "stdio", Command: "a"}, {Name: "wiki", Transport: "stdio", Command: "b"}}); err != nil {
		return err
	}
	if err := s.AddSessionInSlot(Session{Name: "lead", ChannelID: "1", Agent: "old", MemoryAgent: "old", AgentReview: &forge.AgentReview{Agent: "old", PullRequest: 7, State: forge.AgentReviewRunning}, LineComments: []localreview.Comment{{ID: "c1", Author: "old", ByAgent: true, Replies: []localreview.Reply{{Author: "old", ByAgent: true}, {Author: "human"}}}, {ID: "c2", Author: "human"}}}, nil); err != nil {
		return err
	}
	if err := s.AddSessionInSlot(Session{Name: "archived", ChannelID: "2", Agent: "old", Archived: true}, nil); err != nil {
		return err
	}
	if err := s.AddSessionInSlot(Session{Name: "other", ChannelID: "3", Agent: "keep", MemoryAgent: "keep", AgentReview: &forge.AgentReview{Agent: "keep", State: forge.AgentReviewRunning}}, nil); err != nil {
		return err
	}
	if err := s.PutSchedule(schedule.Schedule{Name: "daily", Task: "report", Agent: "old"}); err != nil {
		return err
	}
	if err := s.PutSchedule(schedule.Schedule{Name: "weekly", Task: "report", Agent: "keep"}); err != nil {
		return err
	}
	if err := s.SetMCPAgentUse("old", "docs", true); err != nil {
		return err
	}
	if err := s.SetMCPAgentUse("keep", "wiki", true); err != nil {
		return err
	}
	_, err := s.SetSkillAgentUse("old", skilllibrary.Activation{Name: "review"}, true)
	return err
}

func TestRenameAgentFollowsItsSessions(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	must(t, seedAgentNames(s))
	must(t, s.RenameAgent("old", "fresh"))

	lead, _ := s.FindSession("lead")
	if lead.Agent != "fresh" || lead.MemoryAgent != "fresh" {
		t.Fatalf("lead agent = %q, memory agent = %q, want both fresh", lead.Agent, lead.MemoryAgent)
	}
	if lead.AgentReview == nil || lead.AgentReview.Agent != "fresh" || lead.AgentReview.PullRequest != 7 {
		t.Fatalf("lead review = %+v, want agent fresh and its other fields kept", lead.AgentReview)
	}
	if got := lead.LineComments[0]; got.Author != "fresh" || got.Replies[0].Author != "fresh" {
		t.Fatalf("agent comment and reply authors = %q, %q, want fresh", got.Author, got.Replies[0].Author)
	}
	if got := lead.LineComments[0].Replies[1].Author; got != "human" {
		t.Fatalf("human reply author = %q, want human", got)
	}
	if got := lead.LineComments[1].Author; got != "human" {
		t.Fatalf("human comment author = %q, want human", got)
	}
	archived, _ := s.FindSession("archived")
	if archived.Agent != "fresh" {
		t.Fatalf("archived session agent = %q, want fresh", archived.Agent)
	}
	other, _ := s.FindSession("other")
	if other.Agent != "keep" || other.MemoryAgent != "keep" || other.AgentReview.Agent != "keep" {
		t.Fatalf("other session = %+v, want its agent untouched", other)
	}
}

func TestRenameAgentFollowsItsSchedulesAndSettings(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	must(t, seedAgentNames(s))
	must(t, s.RenameAgent("old", "fresh"))

	if got := s.Schedules[0].Agent; got != "fresh" {
		t.Fatalf("daily schedule agent = %q, want fresh", got)
	}
	if got := s.Schedules[1].Agent; got != "keep" {
		t.Fatalf("weekly schedule agent = %q, want keep", got)
	}
	if got := s.MCPAgentUse; !maps.EqualFunc(got, map[string][]string{"fresh": {"docs"}, "keep": {"wiki"}}, slices.Equal[[]string]) {
		t.Fatalf("MCP agent use = %v, want the old set under fresh and keep's untouched", got)
	}
	if got := s.SkillAgentUse["fresh"]; len(got) != 1 || got[0].Name != "review" {
		t.Fatalf("skill agent use under fresh = %v, want review", got)
	}
	if _, kept := s.SkillAgentUse["old"]; kept {
		t.Fatal("skill agent use still under the old name")
	}
}

func TestRenameAgentDropsStaleSettingsUnderTheNewName(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	must(t, s.AddMCPServers([]mcp.Record{{Name: "docs", Transport: "stdio", Command: "a"}, {Name: "wiki", Transport: "stdio", Command: "b"}}))
	must(t, s.SetMCPAgentUse("fresh", "wiki", true))
	_, err := s.SetSkillAgentUse("fresh", skilllibrary.Activation{Name: "stale"}, true)
	must(t, err)
	must(t, s.RenameAgent("old", "fresh"))
	if _, found := s.MCPAgentUse["fresh"]; found {
		t.Fatalf("MCP agent use under fresh = %v, want the stale entry gone", s.MCPAgentUse["fresh"])
	}
	if _, found := s.SkillAgentUse["fresh"]; found {
		t.Fatalf("skill agent use under fresh = %v, want the stale entry gone", s.SkillAgentUse["fresh"])
	}
}

func TestRenameAgentRestoresEverythingWhenTheWriteFails(t *testing.T) {
	runRollbackCases(t, []rollbackCase{
		{
			name: "RenameAgent",
			seed: seedAgentNames,
			mutate: func(s *State) error {
				return s.RenameAgent("old", "fresh")
			},
		},
	})
}

func TestRenameAgentNotifiesTheObserversOnceSaved(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	must(t, seedAgentNames(s))
	var names []string
	s.OnAgentRenamed(func(oldName, newName string) {
		names = append(names, oldName+">"+newName)
	})
	must(t, s.RenameAgent("old", "new"))
	if want := []string{"old>new"}; !slices.Equal(names, want) {
		t.Fatalf("observers saw %v, want %v", names, want)
	}
}
