package agent

import (
	"log/slog"
	"maps"
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
)

// Delegates offers the agents of Store, with the worker roles they declare, to whoever hands work over.
type Delegates struct {
	Store    *Store
	Messages *clitext.Messages
	Log      *slog.Logger
}

// Agents returns one row per agent, then one per worker role it declares.
func (d Delegates) Agents() []contracts.AgentInfo {
	agents, _ := d.AgentsAndUnreadableWorkerRoles(i18n.English)
	return agents
}

// AgentsAndUnreadableWorkerRoles returns the same rows, and by agent why its worker roles cannot be read, in lang.
func (d Delegates) AgentsAndUnreadableWorkerRoles(lang i18n.Language) ([]contracts.AgentInfo, map[string]string) {
	list, err := d.Store.List()
	if err != nil {
		d.Log.Warn("agent roster unreadable, no agent is offered for delegation", "err", err)
		return nil, nil
	}
	out := make([]contracts.AgentInfo, 0, len(list))
	var unreadable map[string]string
	for i := range list {
		entry := &list[i]
		out = append(out, contracts.AgentInfo{Name: entry.Name, Backend: entry.Backend, Tags: entry.Tags})
		if refusal := entry.RolesRefusal(); refusal != nil {
			if unreadable == nil {
				unreadable = make(map[string]string)
			}
			unreadable[entry.Name], _ = d.Messages.ErrorText(lang, refusal)
			continue
		}
		for _, role := range slices.Sorted(maps.Keys(entry.WorkerModels)) {
			out = append(out, contracts.AgentInfo{Name: entry.Name, Backend: entry.Backend, Tags: entry.Tags, Role: role, Model: entry.WorkerModels[role]})
		}
	}
	return out, unreadable
}
