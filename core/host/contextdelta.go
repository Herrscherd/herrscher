package host

import (
	"path/filepath"
	"strings"

	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

// EnvContextDelta sets the daemon's default for the context delta: a block is sent only when it changed since the previous turn, for a session whose backend keeps its history. Unset, the configuration decides; a false spelling turns it off. An agent's own setting wins over it.
const EnvContextDelta = "HERRSCHER_CONTEXT_DELTA"

const valueParam = "Value"

type contextDeltaSwitch int

const (
	contextDeltaUnset contextDeltaSwitch = iota
	contextDeltaOn
	contextDeltaOff
	contextDeltaUnknown
)

func parseContextDeltaSwitch(raw string) contextDeltaSwitch {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return contextDeltaUnset
	case "1", "true", "on", "yes":
		return contextDeltaOn
	case "0", "false", "off", "no":
		return contextDeltaOff
	}
	return contextDeltaUnknown
}

func resolveContextDelta(owner *hostMessages, raw string, fallback bool, where string) (bool, error) {
	parsed := parseContextDeltaSwitch(raw)
	if parsed == contextDeltaUnknown {
		return false, wrapHost(owner, config.ContextDeltaValueError{Source: config.ContextDeltaFromEnv, Raw: strings.TrimSpace(raw)}, where, map[string]any{nameParam: EnvContextDelta, valueParam: strings.TrimSpace(raw)})
	}
	if parsed == contextDeltaUnset {
		return fallback, nil
	}
	return parsed == contextDeltaOn, nil
}

func contextDeltaSetting(owner *hostMessages, getenv func(string) string, configured config.Config) (bool, error) {
	return resolveContextDelta(owner, getenv(EnvContextDelta), configured.ContextDeltaEnabled(), "serve.context_delta")
}

// AgentContextDelta reports whether the context delta is on for the agent named name, whose home lies under agentsRoot. The agent's <home>/context-delta file wins over the daemon default rawEnv, which is the HERRSCHER_CONTEXT_DELTA value the daemon handed down. An agent without the file gets that default; a file with an unknown value is an error that stops the session from starting.
func AgentContextDelta(owner *Messages, agentsRoot, name, rawEnv string) (bool, error) {
	global, err := resolveContextDelta(owner.owner, rawEnv, false, "serve.context_delta")
	if err != nil {
		return false, err
	}
	found, ok := agent.NewStore(agentsRoot).Get(name)
	if !ok {
		return global, nil
	}
	if found.ContextDelta == agent.ContextDeltaUnknown {
		return false, wrapHost(owner.owner, config.ContextDeltaValueError{Source: config.ContextDeltaFromAgentFile, Raw: found.ContextDeltaValue}, "session.context_delta_file", map[string]any{nameParam: name, pathParam: filepath.Join(found.Home, agent.ContextDeltaFile)})
	}
	if found.ContextDelta == agent.ContextDeltaInherit {
		return global, nil
	}
	return found.ContextDelta == agent.ContextDeltaOn, nil
}
