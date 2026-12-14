package host

import (
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestApplyOrchestratorScopeMarksAGovernedProjectExplicit(t *testing.T) {
	var explicit contracts.PluginConfig
	ApplyOrchestratorScope(&explicit, "sess", "herrscher", "", "", "", 0, true)
	if got := explicit.Get("memory.project-explicit"); got != "true" {
		t.Fatalf("memory.project-explicit = %q, want true", got)
	}

	var personal contracts.PluginConfig
	ApplyOrchestratorScope(&personal, "sess", "herrscher", "", "", "", 0, false)
	if got := personal.Get("memory.project-explicit"); got != "" {
		t.Fatalf("memory.project-explicit = %q on a personal project, want it absent", got)
	}
}

func governedStateFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state.json")
	store, loadErr := state.LoadState(path)
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	if err := store.AddPerson(state.Person{ID: "alice", Name: "alice"}); err != nil {
		t.Fatal(err)
	}
	if err := store.AddProject(state.Project{Name: "herrscher", Repos: []string{"herrscher"}}); err != nil {
		t.Fatal(err)
	}
	if err := store.AddProject(state.Project{Name: "personal", Repos: []string{"personal"}}); err != nil {
		t.Fatal(err)
	}
	if err := store.AddProjectMember("herrscher", "alice", state.ProjectRoleAdmin, state.PersonActor("alice"), now); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestProjectGovernedReadsMembershipFromTheStateFile(t *testing.T) {
	path := governedStateFile(t)

	governed, err := ProjectGoverned(path, "herrscher")
	if err != nil || !governed {
		t.Fatalf("governed project = %v, %v; want true, nil", governed, err)
	}
	personal, err := ProjectGoverned(path, "personal")
	if err != nil || personal {
		t.Fatalf("personal project = %v, %v; want false, nil", personal, err)
	}
	none, err := ProjectGoverned("", "herrscher")
	if err != nil || none {
		t.Fatalf("without a state file = %v, %v; want false, nil", none, err)
	}
}
