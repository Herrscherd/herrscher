package host

import (
	"maps"
	"path/filepath"
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

type storeRoster struct {
	store    *agent.Store
	messages *hostMessages
}

// DefaultAgentsRoot returns the directory holding agent homes, derived the same
// way the daemon derives it (the "agents" dir beside the state file), so the
// separate bridge process resolves the identical roster the coordinator sees.
func DefaultAgentsRoot() string {
	return filepath.Join(filepath.Dir(DefaultStatePath()), "agents")
}

// NewRoster builds a RosterProvider over the agent homes under root.
func NewRoster(root string) contracts.RosterProvider {
	return storeRoster{store: agent.NewStore(root), messages: newHostMessages()}
}

func (r storeRoster) AgentsWithWorkerRoles(lang i18n.Language) ([]contracts.AgentInfo, map[string]map[string]string, map[string]string) {
	list, err := r.store.List()
	if err != nil {
		return nil, nil, nil
	}
	out := make([]contracts.AgentInfo, 0, len(list))
	var roles map[string]map[string]string
	var unreadable map[string]string
	for i := range list {
		entry := &list[i]
		out = append(out, contracts.AgentInfo{Name: entry.Name, Backend: entry.Backend, Tags: entry.Tags})
		if entry.WorkerModelsErr != nil {
			if unreadable == nil {
				unreadable = make(map[string]string)
			}
			cause := &workerModelsError{messages: r.messages, Agent: entry.Name, Cause: entry.WorkerModelsErr}
			unreadable[entry.Name] = cause.render(r.messages, lang)
			continue
		}
		if len(entry.WorkerModels) == 0 {
			continue
		}
		if roles == nil {
			roles = make(map[string]map[string]string)
		}
		roles[entry.Name] = entry.WorkerModels
	}
	return out, roles, unreadable
}

func (r storeRoster) Agents() []contracts.AgentInfo {
	list, err := r.store.List()
	if err != nil {
		return nil
	}
	out := make([]contracts.AgentInfo, 0, len(list))
	for i := range list {
		entry := &list[i]
		out = append(out, contracts.AgentInfo{Name: entry.Name, Backend: entry.Backend, Tags: entry.Tags})
		if entry.WorkerModelsErr != nil {
			continue
		}
		for _, role := range slices.Sorted(maps.Keys(entry.WorkerModels)) {
			out = append(out, contracts.AgentInfo{Name: entry.Name, Backend: entry.Backend, Tags: entry.Tags, Role: role, Model: entry.WorkerModels[role]})
		}
	}
	return out
}
