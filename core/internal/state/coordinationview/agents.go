package coordinationview

import (
	"log/slog"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/session/coordination"
)

// Roster reads the agents kept on disk.
type Roster interface {
	Get(name string) (agent.Agent, bool)
	List() ([]agent.Agent, error)
}

// Agents reads the agents a task can be given to.
type Agents struct {
	Roster  Roster
	Belongs agent.InOrganisation
	Log     *slog.Logger
}

// Get returns the agent called name.
func (a Agents) Get(name string) (coordination.Agent, bool) {
	found, ok := a.Roster.Get(name)
	if !ok {
		return coordination.Agent{}, false
	}
	return coordinated(&found), true
}

// Require refuses the agent called name to a person its visibility excludes.
func (a Agents) Require(person, name string) error {
	return agent.Gate{Profiles: a.Roster, Belongs: a.Belongs, Log: a.Log}.Require(person, name)
}

// List returns every agent.
func (a Agents) List() ([]coordination.Agent, error) {
	listed, err := a.Roster.List()
	if err != nil {
		return nil, err
	}
	agents := make([]coordination.Agent, len(listed))
	for idx := range listed {
		agents[idx] = coordinated(&listed[idx])
	}
	return agents, nil
}

func coordinated(read *agent.Agent) coordination.Agent {
	return coordination.Agent{Name: read.Name, Backend: read.Backend, Cmd: read.Cmd, Tags: read.Tags, Roles: read.WorkerModels, RolesErr: read.RolesRefusal()}
}
