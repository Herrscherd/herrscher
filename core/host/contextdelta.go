package host

import (
	"errors"
	"path/filepath"
	"strings"

	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

// EnvContextDelta sets the daemon's default for the context delta: a block is sent only when it changed since the previous turn, for a session whose backend keeps its history. Unset, the configuration decides; a false spelling turns it off. An agent's own setting wins over it.
const EnvContextDelta = "HERRSCHER_CONTEXT_DELTA"

const valueParam = "Value"

var errContextDeltaValue = errors.New("the context delta takes on or off")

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
	switch parseContextDeltaSwitch(raw) {
	case contextDeltaOn:
		return true, nil
	case contextDeltaOff:
		return false, nil
	case contextDeltaUnknown:
		return false, wrapHost(owner, errContextDeltaValue, where, map[string]any{nameParam: EnvContextDelta, valueParam: strings.TrimSpace(raw)})
	}
	return fallback, nil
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
	switch found.ContextDelta {
	case agent.ContextDeltaOn:
		return true, nil
	case agent.ContextDeltaOff:
		return false, nil
	case agent.ContextDeltaUnknown:
		return false, wrapHost(owner.owner, errContextDeltaValue, "session.context_delta_file", map[string]any{nameParam: name, pathParam: filepath.Join(found.Home, "context-delta")})
	}
	return global, nil
}
