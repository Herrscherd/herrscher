package state

import (
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/projects"
)

func TestAPersonalProjectKeepsItsSessionsReposAndMemoriesAcrossALoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	seeded := NewState(path)
	must(t, seeded.AddSessionInSlot(Session{
		Name: "lead", Project: "neublox", Repo: "web", ChannelID: "1",
		Agent: "builder", MemoryProject: "neublox-lore", MemoryAgent: "lead-agent", ProjectPinned: true,
	}, nil))
	must(t, seeded.AddSessionInSlot(Session{Name: "bob", Project: "neublox", Repo: "api", ChannelID: "2"}, nil))
	must(t, seeded.AddSessionInSlot(Session{Name: "solo", Project: "api", ChannelID: "3"}, nil))
	before, err := LoadState(path)
	must(t, err)
	wantLead, _ := before.FindSession("lead")
	wantProject, wantAgent := wantLead.MemoryRoots()

	back, err := LoadState(path)
	must(t, err)
	lead, _ := back.FindSession("lead")
	if lead.Project != "neublox" || lead.Repo != "web" || lead.Agent != "builder" || !lead.ProjectPinned {
		t.Fatalf("session lead changed across a load: %+v", lead)
	}
	if project, agent := lead.MemoryRoots(); project != wantProject || agent != wantAgent {
		t.Fatalf("memory roots = %q %q, want %q %q", project, agent, wantProject, wantAgent)
	}
	if lead.MemoryProject != "neublox-lore" || lead.MemoryAgent != "lead-agent" {
		t.Fatalf("memory of lead moved across a load: project %q agent %q", lead.MemoryProject, lead.MemoryAgent)
	}
	bob, _ := back.FindSession("bob")
	if bob.Repo != "api" {
		t.Fatalf("repo of bob = %q, want api", bob.Repo)
	}
	if id := back.SnapshotProjects()[0].ID; id == "" || lead.ProjectID != id || bob.ProjectID != id {
		t.Fatalf("sessions of neublox do not carry its identifier %q: lead %q bob %q", id, lead.ProjectID, bob.ProjectID)
	}
	if !back.ElementVisibleTo("neublox", projects.ElementRepo, "web", authz.LocalPersonID, "") {
		t.Fatal("a repository of a personal project hidden from the local person")
	}
}
