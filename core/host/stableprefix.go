package host

import (
	"errors"
	"path/filepath"

	"github.com/Herrscherd/herrscher/core/internal/agent"
)

var errStablePrefixValue = errors.New("stable-prefix file is neither on nor off")

// AgentStablePrefix reports whether the stable prefix is on for the agent named name, whose home lies under agentsRoot. The agent's <home>/stable-prefix file wins over stablePrefixEnabled in config.json, which is off when it is omitted. An agent without the file, or with an empty one, gets the configured default; a file with an unknown value stops the session from starting.
func AgentStablePrefix(owner *Messages, agentsRoot, name string) (bool, error) {
	configured, err := loadHubConfig(owner.owner, "")
	if err != nil {
		return false, err
	}
	global := configured.StablePrefixEnabled()
	found, ok := agent.NewStore(agentsRoot).Get(name)
	if !ok {
		return global, nil
	}
	switch found.StablePrefix {
	case agent.StablePrefixOn:
		return true, nil
	case agent.StablePrefixOff:
		return false, nil
	case agent.StablePrefixUnknown:
		return false, wrapHost(owner.owner, errStablePrefixValue, "session.stable_prefix_file", map[string]any{nameParam: name, pathParam: filepath.Join(found.Home, agent.StablePrefixFile)})
	case agent.StablePrefixInherit:
	}
	return global, nil
}
