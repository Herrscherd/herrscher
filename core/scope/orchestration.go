package scope

import (
	"os"
	"strconv"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

const (
	settingSession          = "session"
	settingProject          = "memory.project"
	settingProjectExplicit  = "memory.project-explicit"
	settingAgent            = "memory.agent"
	settingExtractor        = "memory.extractor"
	settingJournal          = "memory.journal"
	settingConsolidateEvery = "memory.consolidate-every"
	settingLearnedSkills    = "learned-skills"
)

// Work is the piece of work an orchestrator plugin remembers: its session, the memory project and agent it belongs to,
// and how the plugin learns from it. ProjectExplicit tells that the project has members, so that nothing is written to
// it without being named.
type Work struct {
	Session          string
	Project          string
	ProjectExplicit  bool
	Agent            string
	Extractor        string
	Journal          string
	ConsolidateEvery int
}

// Configure hands the work to the settings of a plugin. A value that is not set is left out, so that the plugin keeps
// its own default.
func (w Work) Configure(cfg *contracts.PluginConfig) {
	set(cfg, settingSession, w.Session)
	if w.ProjectExplicit {
		set(cfg, settingProjectExplicit, strconv.FormatBool(true))
	}
	if w.ConsolidateEvery > 0 {
		set(cfg, settingConsolidateEvery, strconv.Itoa(w.ConsolidateEvery))
	}
	for key, value := range map[string]string{
		settingProject:   w.Project,
		settingAgent:     w.Agent,
		settingExtractor: w.Extractor,
		settingJournal:   w.Journal,
	} {
		if value != "" {
			set(cfg, key, value)
		}
	}
}

// LearnedSkills is what the operator chose for the skills an orchestrator plugin learns. When nothing is Chosen, the
// plugin decides.
type LearnedSkills struct {
	Chosen  bool
	Enabled bool
}

// Configure hands the choice to the settings of a plugin, unless its own setting is given.
func (l LearnedSkills) Configure(cfg *contracts.PluginConfig) {
	if !l.Chosen || cfg.Get(settingLearnedSkills) != "" {
		return
	}
	set(cfg, settingLearnedSkills, strconv.FormatBool(l.Enabled))
}

// LearnedSkillsVariable returns the environment variable that decides the learned skills of the installed orchestrator
// plugins and its value, both empty when no plugin has that setting.
func LearnedSkillsVariable() (string, string) {
	orchestrators := plugin.Default.Orchestrators()
	for index := range orchestrators {
		config := orchestrators[index].Manifest.Config
		for position := range config {
			if setting := &config[position]; setting.Key == settingLearnedSkills {
				return setting.Env, os.Getenv(setting.Env)
			}
		}
	}
	return "", ""
}

func set(cfg *contracts.PluginConfig, key, value string) {
	if cfg.Settings == nil {
		cfg.Settings = make(map[string]string)
	}
	cfg.Settings[key] = value
}
