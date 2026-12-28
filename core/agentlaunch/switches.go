package agentlaunch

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

// Switch is a per-agent switch as a session starts with it: On, and Warning, the operator notice when the agent's file holds neither on nor off and is read as off, empty otherwise.
type Switch struct {
	On      bool
	Warning string
}

func (s switchSetting) forAgent(owner *clitext.Messages, lang i18n.Language, agentsRoot, name, rawEnv string) Switch {
	global, _ := s.fromEnv(rawEnv, false)
	found, ok := agent.NewStore(agentsRoot).Get(name)
	if !ok {
		return Switch{On: global}
	}
	value, raw := s.agentSwitch(found)
	switch value {
	case agent.SwitchUnknown:
		path := filepath.Join(found.Home, s.fileName)
		return Switch{Warning: owner.For(lang).Text(s.fileWarning, map[string]any{clitext.ParamName: name, clitext.ParamVaultPath: path, clitext.ParamValue: strconv.Quote(config.Shortened(raw))})}
	case agent.SwitchOn:
		return Switch{On: true}
	case agent.SwitchOff:
		return Switch{}
	case agent.SwitchInherit:
	}
	return Switch{On: global}
}

func contextDeltaSetting(getenv func(string) string, configured config.Config) (bool, *config.IgnoredValue) {
	setting := contextDeltaSwitch()
	return setting.fromEnv(getenv(EnvContextDelta), setting.configured(configured))
}

func stablePrefixSetting(getenv func(string) string, configured config.Config) (bool, *config.IgnoredValue) {
	setting := stablePrefixSwitch()
	return setting.fromEnv(getenv(EnvStablePrefix), setting.configured(configured))
}

// DaemonSwitches reads the daemon defaults of the context delta and of the stable prefix, and the values it had to ignore.
func DaemonSwitches(getenv func(string) string, configured config.Config) (bool, bool, []config.IgnoredValue) {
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

// ContextDelta reports whether the context delta is on for the agent named name, whose home lies under agentsRoot. The agent's <home>/context-delta file wins over the daemon default rawEnv, the HERRSCHER_CONTEXT_DELTA value the daemon handed down. An agent without the file gets that default; a file with an unknown value is read as off, with a warning rendered in lang.
func ContextDelta(owner *clitext.Messages, lang i18n.Language, agentsRoot, name, rawEnv string) Switch {
	return contextDeltaSwitch().forAgent(owner, lang, agentsRoot, name, rawEnv)
}

// StablePrefix reports whether the stable prefix is on for the agent named name, whose home lies under agentsRoot. The agent's <home>/stable-prefix file wins over the daemon default rawEnv, the HERRSCHER_STABLE_PREFIX value the daemon handed down. An agent without the file gets that default; a file with an unknown value is read as off, with a warning rendered in lang.
func StablePrefix(owner *clitext.Messages, lang i18n.Language, agentsRoot, name, rawEnv string) Switch {
	return stablePrefixSwitch().forAgent(owner, lang, agentsRoot, name, rawEnv)
}
