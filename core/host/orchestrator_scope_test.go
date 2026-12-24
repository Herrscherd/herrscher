package host

import (
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/projects"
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

func TestLearnedSkillsDaemonDefaultFillsOnlyAnUnsetPlugin(t *testing.T) {
	cases := []struct {
		name   string
		env    string
		daemon string
		want   string
	}{
		{name: "daemon on enables", daemon: approval.SwitchOn, want: "true"},
		{name: "daemon off disables", daemon: approval.SwitchOff, want: "false"},
		{name: "no daemon default keeps the plugin default", want: ""},
		{name: "explicit env false beats daemon on", env: "false", daemon: approval.SwitchOn, want: "false"},
		{name: "explicit env true beats daemon off", env: "true", daemon: approval.SwitchOff, want: "true"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := contracts.PluginConfig{Settings: make(map[string]string)}
			if tc.env != "" {
				cfg.Settings["learned-skills"] = tc.env
			}
			ApplyLearnedSkillsDefault(&cfg, tc.daemon)
			if got := cfg.Get("learned-skills"); got != tc.want {
				t.Fatalf("learned-skills = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestLearnedSkillsDefaultIsReadFromTheStateFileForASessionWithoutAnAgent(t *testing.T) {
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
	daemon, err := LearnedSkillsDefault(path)
	if err != nil || daemon != approval.SwitchOn {
		t.Fatalf("daemon default = %q, %v; want on, nil", daemon, err)
	}
	cfg := contracts.PluginConfig{Settings: make(map[string]string)}
	ApplyOrchestratorScope(&cfg, "sess", "", "", "", "", 0, false)
	ApplyLearnedSkillsDefault(&cfg, daemon)
	if got := cfg.Get("learned-skills"); got != "true" {
		t.Fatalf("a session without agent gets learned-skills %q, want true", got)
	}
}

func TestLearnedSkillsDefaultWithoutAStateFileIsEmpty(t *testing.T) {
	daemon, err := LearnedSkillsDefault("")
	if err != nil || daemon != "" {
		t.Fatalf("daemon default = %q, %v; want empty, nil", daemon, err)
	}
}
