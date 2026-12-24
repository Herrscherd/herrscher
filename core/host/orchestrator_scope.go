package host

import (
	"os"
	"strconv"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const learnedSkillsKey = "learned-skills"

// ProjectGoverned reports whether project, read from the state file at statePath, has members.
func ProjectGoverned(statePath, project string) (bool, error) {
	if statePath == "" || project == "" {
		return false, nil
	}
	store, err := state.ReadState(statePath)
	if err != nil {
		return false, err
	}
	return store.ProjectGoverned(project), nil
}

// SessionMayPin reports whether the session in the state file at statePath may be moved to project.
func SessionMayPin(statePath, session, project string) (bool, error) {
	if statePath == "" || session == "" || project == "" {
		return true, nil
	}
	store, err := state.ReadState(statePath)
	if err != nil {
		return false, err
	}
	return store.SessionMayPinProject(session, project), nil
}

// LearnedSkillsDefault returns the daemon-wide learned-skills value stored at statePath, or "" when none is set.
func LearnedSkillsDefault(statePath string) (string, error) {
	if statePath == "" {
		return "", nil
	}
	store, err := state.ReadState(statePath)
	if err != nil {
		return "", err
	}
	return store.ExecutionDefaults().LearnedSkills, nil
}

func learnedSkillsEnvironment() (string, string) {
	orchestrators := contracts.Default.Orchestrators()
	for index := range orchestrators {
		config := orchestrators[index].Manifest.Config
		for position := range config {
			if setting := &config[position]; setting.Key == learnedSkillsKey {
				return setting.Env, os.Getenv(setting.Env)
			}
		}
	}
	return "", ""
}

// ApplyLearnedSkillsDefault fills an unset learned-skills setting from the daemon default, never overriding an explicit value.
func ApplyLearnedSkillsDefault(cfg *contracts.PluginConfig, daemonDefault string) {
	if daemonDefault == "" || cfg.Get(learnedSkillsKey) != "" {
		return
	}
	if cfg.Settings == nil {
		cfg.Settings = make(map[string]string)
	}
	cfg.Settings[learnedSkillsKey] = strconv.FormatBool(daemonDefault == approval.SwitchOn)
}

// ApplyOrchestratorScope threads a session's runtime scope into an orchestrator
// plugin's config bag. It is the single source of truth for these Settings keys,
// shared by the live bridge (bridge.go) and the one-shot seed so the two paths
// cannot drift when a scope key is added or renamed. Empty optional values are
// omitted so a plain/unconfigured run's config stays byte-for-byte unchanged.
func ApplyOrchestratorScope(cfg *contracts.PluginConfig, session, project, agent, extractor, journal string, consolidateEvery int, explicitProject bool) {
	if cfg.Settings == nil {
		cfg.Settings = make(map[string]string)
	}
	cfg.Settings[keySession] = session
	if project != "" {
		cfg.Settings["memory.project"] = project
	}
	if explicitProject {
		cfg.Settings["memory.project-explicit"] = valueTrue
	}
	if agent != "" {
		cfg.Settings["memory.agent"] = agent
	}
	if extractor != "" {
		cfg.Settings["memory.extractor"] = extractor
	}
	if journal != "" {
		cfg.Settings["memory.journal"] = journal
	}
	if consolidateEvery > 0 {
		cfg.Settings["memory.consolidate-every"] = strconv.Itoa(consolidateEvery)
	}
}
