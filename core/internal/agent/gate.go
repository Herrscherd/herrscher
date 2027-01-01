package agent

import "log/slog"

// Profiles reads an agent by its name.
type Profiles interface {
	Get(name string) (Agent, bool)
}

// Gate decides who may make an agent work. An agent that does not exist is left to the caller to refuse, and an empty name needs no agent.
type Gate struct {
	Profiles Profiles
	Belongs  InOrganisation
	Log      *slog.Logger
}

// Require refuses person the use of the agent called name when its visibility excludes them, and logs the agent whose visibility cannot be read.
func (g Gate) Require(person, name string) error {
	if name == "" {
		return nil
	}
	current, found := g.Profiles.Get(name)
	if !found {
		return nil
	}
	if current.VisibilityErr != nil && g.Log != nil {
		g.Log.Warn("agent visibility unreadable, the agent is closed to everyone but the local person", "agent", name, "err", current.VisibilityErr)
	}
	return MayUse(person, current, g.Belongs)
}
