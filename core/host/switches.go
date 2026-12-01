package host

import (
	"path/filepath"
	"strings"

	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

// EnvContextDelta names the environment variable that carries the daemon's default for the context delta switch.
const EnvContextDelta = "HERRSCHER_CONTEXT_DELTA"

// EnvStablePrefix names the environment variable that carries the daemon's default for the stable prefix switch.
const EnvStablePrefix = "HERRSCHER_STABLE_PREFIX"

const valueParam = "Value"

type switchSetting struct {
	env         string
	envSource   config.SwitchSource
	fileName    string
	fileSource  config.SwitchSource
	configKey   string
	envWhere    string
	fileWhere   string
	configured  func(config.Config) bool
	agentSwitch func(agent.Agent) (agent.Switch, string)
}

func contextDeltaSwitch() switchSetting {
	return switchSetting{
		env:         EnvContextDelta,
		envSource:   config.ContextDeltaFromEnv,
		fileName:    agent.ContextDeltaFile,
		fileSource:  config.ContextDeltaFromAgentFile,
		configKey:   config.ContextDeltaKey,
		envWhere:    "serve.context_delta",
		fileWhere:   "session.context_delta_file",
		configured:  config.Config.ContextDeltaEnabled,
		agentSwitch: func(a agent.Agent) (agent.Switch, string) { return a.ContextDelta, a.ContextDeltaValue },
	}
}

func stablePrefixSwitch() switchSetting {
	return switchSetting{
		env:         EnvStablePrefix,
		envSource:   config.StablePrefixFromEnv,
		fileName:    agent.StablePrefixFile,
		fileSource:  config.StablePrefixFromAgentFile,
		configKey:   config.StablePrefixKey,
		envWhere:    "serve.stable_prefix",
		fileWhere:   "session.stable_prefix_file",
		configured:  config.Config.StablePrefixEnabled,
		agentSwitch: func(a agent.Agent) (agent.Switch, string) { return a.StablePrefix, a.StablePrefixValue },
	}
}

func (s switchSetting) fromEnv(owner *hostMessages, raw string, fallback bool) (bool, error) {
	trimmed := strings.TrimSpace(raw)
	switch agent.ParseSwitch(trimmed) {
	case agent.SwitchUnknown:
		return false, wrapHost(owner, config.SwitchValueError{Key: s.env, Source: s.envSource, Raw: trimmed}, s.envWhere, map[string]any{nameParam: s.env, valueParam: trimmed})
	case agent.SwitchInherit:
		return fallback, nil
	case agent.SwitchOn:
		return true, nil
	case agent.SwitchOff:
		return false, nil
	}
	return fallback, nil
}

func (s switchSetting) forAgent(owner *Messages, agentsRoot, name, rawEnv string) (bool, error) {
	global, err := s.fromEnv(owner.owner, rawEnv, false)
	if err != nil {
		return false, err
	}
	found, ok := agent.NewStore(agentsRoot).Get(name)
	if !ok {
		return global, nil
	}
	value, raw := s.agentSwitch(found)
	switch value {
	case agent.SwitchUnknown:
		return false, wrapHost(owner.owner, config.SwitchValueError{Key: s.fileName, Source: s.fileSource, Raw: raw}, s.fileWhere, map[string]any{nameParam: name, pathParam: filepath.Join(found.Home, s.fileName)})
	case agent.SwitchOn:
		return true, nil
	case agent.SwitchOff:
		return false, nil
	case agent.SwitchInherit:
		return global, nil
	}
	return global, nil
}

func contextDeltaSetting(owner *hostMessages, getenv func(string) string, configured config.Config) (bool, error) {
	setting := contextDeltaSwitch()
	return setting.fromEnv(owner, getenv(EnvContextDelta), setting.configured(configured))
}

func stablePrefixSetting(owner *hostMessages, getenv func(string) string, configured config.Config) (bool, error) {
	setting := stablePrefixSwitch()
	return setting.fromEnv(owner, getenv(EnvStablePrefix), setting.configured(configured))
}

func daemonSwitches(owner *hostMessages, getenv func(string) string, configured config.Config) (bool, bool, error) {
	contextDelta, err := contextDeltaSetting(owner, getenv, configured)
	if err != nil {
		return false, false, err
	}
	stablePrefix, err := stablePrefixSetting(owner, getenv, configured)
	if err != nil {
		return false, false, err
	}
	return contextDelta, stablePrefix, nil
}

// AgentContextDelta reports whether the context delta is on for the agent named name, whose home lies under agentsRoot. The agent's <home>/context-delta file wins over the daemon default rawEnv, the HERRSCHER_CONTEXT_DELTA value the daemon handed down. An agent without the file gets that default; a file with an unknown value stops the session from starting.
func AgentContextDelta(owner *Messages, agentsRoot, name, rawEnv string) (bool, error) {
	return contextDeltaSwitch().forAgent(owner, agentsRoot, name, rawEnv)
}

// AgentStablePrefix reports whether the stable prefix is on for the agent named name, whose home lies under agentsRoot. The agent's <home>/stable-prefix file wins over the daemon default rawEnv, the HERRSCHER_STABLE_PREFIX value the daemon handed down. An agent without the file gets that default; a file with an unknown value stops the session from starting.
func AgentStablePrefix(owner *Messages, agentsRoot, name, rawEnv string) (bool, error) {
	return stablePrefixSwitch().forAgent(owner, agentsRoot, name, rawEnv)
}
