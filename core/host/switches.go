package host

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Herrscherd/herrscher/core/clitext"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

// EnvContextDelta names the environment variable that carries the daemon's default for the context delta switch.
const EnvContextDelta = "HERRSCHER_CONTEXT_DELTA"

// EnvStablePrefix names the environment variable that carries the daemon's default for the stable prefix switch.
const EnvStablePrefix = "HERRSCHER_STABLE_PREFIX"

type switchSetting struct {
	env         string
	fileName    string
	fileWarning clitext.Key
	configured  func(config.Config) bool
	agentSwitch func(agent.Agent) (agent.Switch, string)
}

func contextDeltaSwitch() switchSetting {
	return switchSetting{
		env:         EnvContextDelta,
		fileName:    agent.ContextDeltaFile,
		fileWarning: clitext.WarnContextDeltaFileIgnored,
		configured:  config.Config.ContextDeltaEnabled,
		agentSwitch: func(a agent.Agent) (agent.Switch, string) { return a.ContextDelta, a.ContextDeltaValue },
	}
}

func stablePrefixSwitch() switchSetting {
	return switchSetting{
		env:         EnvStablePrefix,
		fileName:    agent.StablePrefixFile,
		fileWarning: clitext.WarnStablePrefixFileIgnored,
		configured:  config.Config.StablePrefixEnabled,
		agentSwitch: func(a agent.Agent) (agent.Switch, string) { return a.StablePrefix, a.StablePrefixValue },
	}
}

func (s switchSetting) fromEnv(raw string, fallback bool) (bool, *config.IgnoredValue) {
	trimmed := strings.TrimSpace(raw)
	switch agent.ParseSwitch(trimmed) {
	case agent.SwitchUnknown:
		return false, &config.IgnoredValue{Key: s.env, Value: trimmed, Reason: config.ErrSwitchValue, Fallback: config.FallbackOff}
	case agent.SwitchInherit:
		return fallback, nil
	case agent.SwitchOn:
		return true, nil
	case agent.SwitchOff:
		return false, nil
	}
	return fallback, nil
}

// AgentSwitch is a per-agent switch as a session starts with it: On, and Warning, the operator notice when the agent's file holds neither on nor off and is read as off, empty otherwise.
type AgentSwitch struct {
	On      bool
	Warning string
}

func (s switchSetting) forAgent(owner *clitext.Messages, lang i18n.Language, agentsRoot, name, rawEnv string) AgentSwitch {
	global, _ := s.fromEnv(rawEnv, false)
	found, ok := agent.NewStore(agentsRoot).Get(name)
	if !ok {
		return AgentSwitch{On: global}
	}
	value, raw := s.agentSwitch(found)
	switch value {
	case agent.SwitchUnknown:
		path := filepath.Join(found.Home, s.fileName)
		return AgentSwitch{Warning: owner.For(lang).Text(s.fileWarning, map[string]any{clitext.ParamName: name, clitext.ParamVaultPath: path, clitext.ParamValue: strconv.Quote(config.Shortened(raw))})}
	case agent.SwitchOn:
		return AgentSwitch{On: true}
	case agent.SwitchOff:
		return AgentSwitch{}
	case agent.SwitchInherit:
	}
	return AgentSwitch{On: global}
}

func contextDeltaSetting(getenv func(string) string, configured config.Config) (bool, *config.IgnoredValue) {
	setting := contextDeltaSwitch()
	return setting.fromEnv(getenv(EnvContextDelta), setting.configured(configured))
}

func stablePrefixSetting(getenv func(string) string, configured config.Config) (bool, *config.IgnoredValue) {
	setting := stablePrefixSwitch()
	return setting.fromEnv(getenv(EnvStablePrefix), setting.configured(configured))
}

func daemonSwitches(getenv func(string) string, configured config.Config) (bool, bool, []config.IgnoredValue) {
	var ignored []config.IgnoredValue
	contextDelta, contextIgnored := contextDeltaSetting(getenv, configured)
	if contextIgnored != nil {
		ignored = append(ignored, *contextIgnored)
	}
	stablePrefix, stableIgnored := stablePrefixSetting(getenv, configured)
	if stableIgnored != nil {
		ignored = append(ignored, *stableIgnored)
	}
	return contextDelta, stablePrefix, ignored
}

// AgentContextDelta reports whether the context delta is on for the agent named name, whose home lies under agentsRoot. The agent's <home>/context-delta file wins over the daemon default rawEnv, the HERRSCHER_CONTEXT_DELTA value the daemon handed down. An agent without the file gets that default; a file with an unknown value is read as off, with a warning rendered in lang.
func AgentContextDelta(owner *clitext.Messages, lang i18n.Language, agentsRoot, name, rawEnv string) AgentSwitch {
	return contextDeltaSwitch().forAgent(owner, lang, agentsRoot, name, rawEnv)
}

// AgentStablePrefix reports whether the stable prefix is on for the agent named name, whose home lies under agentsRoot. The agent's <home>/stable-prefix file wins over the daemon default rawEnv, the HERRSCHER_STABLE_PREFIX value the daemon handed down. An agent without the file gets that default; a file with an unknown value is read as off, with a warning rendered in lang.
func AgentStablePrefix(owner *clitext.Messages, lang i18n.Language, agentsRoot, name, rawEnv string) AgentSwitch {
	return stablePrefixSwitch().forAgent(owner, lang, agentsRoot, name, rawEnv)
}
