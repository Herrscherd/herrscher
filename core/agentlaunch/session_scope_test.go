package agentlaunch

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/scope"
)

func governedStateFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state.json")
	store, loadErr := state.LoadState(path)
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	if err := store.AddPerson(organisation.Person{ID: "alice", Name: "alice"}); err != nil {
		t.Fatal(err)
	}
	if err := store.AddProject(projects.Project{Name: "herrscher", Repos: []string{"herrscher"}}); err != nil {
		t.Fatal(err)
	}
	if err := store.AddProject(projects.Project{Name: "personal", Repos: []string{"personal"}}); err != nil {
		t.Fatal(err)
	}
	if err := store.AddProjectMember("herrscher", "alice", projects.RoleAdmin, authz.PersonActor("alice"), now); err != nil {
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

func TestLearnedSkillsDefaultIsReadFromTheStateFile(t *testing.T) {
	path := governedStateFile(t)
	store, err := state.LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.ChangeExecutionDefaults(func(current approval.ExecutionDefaults) (approval.ExecutionDefaults, error) {
		current.LearnedSkills = approval.SwitchOn
		return current, nil
	}); err != nil {
		t.Fatal(err)
	}
	chosen, err := LearnedSkillsDefault(path)
	if err != nil || chosen != (scope.LearnedSkills{Chosen: true, Enabled: true}) {
		t.Fatalf("daemon default = %+v, %v; want learned skills enabled", chosen, err)
	}
}

func TestLearnedSkillsDefaultWithoutAStateFileLeavesThePluginDecide(t *testing.T) {
	chosen, err := LearnedSkillsDefault("")
	if err != nil || chosen.Chosen {
		t.Fatalf("daemon default = %+v, %v; want nothing chosen", chosen, err)
	}
}
