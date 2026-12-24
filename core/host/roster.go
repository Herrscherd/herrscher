package host

import (
	"log/slog"
	"maps"
	"path/filepath"
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

type storeRoster struct {
	store    *agent.Store
	messages *clitext.Messages
}

// DefaultAgentsRoot returns the directory holding agent homes, derived the same
// way the daemon derives it (the "agents" dir beside the state file), so the
// separate bridge process resolves the identical roster the coordinator sees.
func DefaultAgentsRoot() string {
	return filepath.Join(filepath.Dir(DefaultStatePath()), agentsDirName)
}

// NewRoster builds a RosterProvider over the agent homes under root.
func NewRoster(messages *clitext.Messages, root string) contracts.RosterProvider {
	return storeRoster{store: agent.NewStore(root), messages: messages}
}

func (r storeRoster) Agents() []contracts.AgentInfo {
	agents, _ := r.AgentsAndUnreadableWorkerRoles(i18n.English)
	return agents
}

func (r storeRoster) AgentsAndUnreadableWorkerRoles(lang i18n.Language) ([]contracts.AgentInfo, map[string]string) {
	list, err := r.store.List()
	if err != nil {
		slog.Default().Warn("agent roster unreadable, no agent is offered for delegation", "err", err)
		return nil, nil
	}
	out := make([]contracts.AgentInfo, 0, len(list))
	var unreadable map[string]string
	for i := range list {
		entry := &list[i]
		out = append(out, contracts.AgentInfo{Name: entry.Name, Backend: entry.Backend, Tags: entry.Tags})
		if entry.WorkerModelsErr != nil {
			if unreadable == nil {
				unreadable = make(map[string]string)
			}
			cause := &workerModelsError{messages: r.messages, Agent: entry.Name, Cause: entry.WorkerModelsErr}
			unreadable[entry.Name] = cause.Phrase(r.messages, lang)
			continue
		}
		for _, role := range slices.Sorted(maps.Keys(entry.WorkerModels)) {
			out = append(out, contracts.AgentInfo{Name: entry.Name, Backend: entry.Backend, Tags: entry.Tags, Role: role, Model: entry.WorkerModels[role]})
		}
	}
	return out, unreadable
}
