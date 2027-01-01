package scope_test

import (
	"maps"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/scope"
)

const learnedSkillsSetting = "learned-skills"

func TestWorkGivesThePluginOnlyWhatIsSet(t *testing.T) {
	cases := []struct {
		name string
		work scope.Work
		want map[string]string
	}{
		{name: "session alone", work: scope.Work{Session: "sess"}, want: map[string]string{"session": "sess"}},
		{name: "personal project", work: scope.Work{Session: "sess", Project: "orchard"}, want: map[string]string{"session": "sess", "memory.project": "orchard"}},
		{
			name: "governed project",
			work: scope.Work{Session: "sess", Project: "orchard", ProjectExplicit: true},
			want: map[string]string{"session": "sess", "memory.project": "orchard", "memory.project-explicit": "true"},
		},
		{
			name: "everything",
			work: scope.Work{Session: "sess", Project: "orchard", Agent: "bishop", Extractor: "distil", Journal: "calls.log", ConsolidateEvery: 3},
			want: map[string]string{
				"session": "sess", "memory.project": "orchard", "memory.agent": "bishop",
				"memory.extractor": "distil", "memory.journal": "calls.log", "memory.consolidate-every": "3",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var cfg contracts.PluginConfig
			tc.work.Configure(&cfg)
			if !maps.Equal(cfg.Settings, tc.want) {
				t.Fatalf("settings = %v, want %v", cfg.Settings, tc.want)
			}
		})
	}
}

func TestTheChoiceOfLearnedSkillsFillsOnlyAnUnsetPlugin(t *testing.T) {
	enabled, disabled := scope.LearnedSkills{Chosen: true, Enabled: true}, scope.LearnedSkills{Chosen: true}
	cases := []struct {
		name   string
		env    string
		choice scope.LearnedSkills
		want   string
	}{
		{name: "daemon on enables", choice: enabled, want: "true"},
		{name: "daemon off disables", choice: disabled, want: "false"},
		{name: "no daemon default keeps the plugin default"},
		{name: "explicit env false beats daemon on", env: "false", choice: enabled, want: "false"},
		{name: "explicit env true beats daemon off", env: "true", choice: disabled, want: "true"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var cfg contracts.PluginConfig
			if tc.env != "" {
				cfg.Settings = map[string]string{learnedSkillsSetting: tc.env}
			}
			tc.choice.Configure(&cfg)
			if got := cfg.Get(learnedSkillsSetting); got != tc.want {
				t.Fatalf("learned-skills = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestTheLearnedSkillsVariableIsTheOneThePluginDeclares(t *testing.T) {
	saved := plugin.Default
	t.Cleanup(func() { plugin.Default = saved })
	plugin.Default = plugin.Registry{}
	if name, value := scope.LearnedSkillsVariable(); name != "" || value != "" {
		t.Fatalf("variable without a plugin = %q, %q, want none", name, value)
	}
	plugin.Register(plugin.Plugin{Manifest: contracts.Manifest{
		Kind:     "fake",
		Category: contracts.CategoryOrchestrator,
		Config:   []contracts.Setting{{Key: "other", Env: "MEMORY_OTHER"}, {Key: learnedSkillsSetting, Env: "MEMORY_LEARNED_SKILLS"}},
	}})
	t.Setenv("MEMORY_LEARNED_SKILLS", "false")
	if name, value := scope.LearnedSkillsVariable(); name != "MEMORY_LEARNED_SKILLS" || value != "false" {
		t.Fatalf("variable = %q, %q, want the one the plugin declares", name, value)
	}
}
