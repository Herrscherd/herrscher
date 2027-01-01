package host

import (
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/access"
	"github.com/Herrscherd/herrscher/core/internal/access/accesscmd"
	"github.com/Herrscherd/herrscher/core/internal/access/pluginwrites"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type roleBook struct {
	store *state.State
}

func (b roleBook) Assignments() map[string]access.Assignment {
	stored := b.store.RoleAssignments()
	assignments := make(map[string]access.Assignment, len(stored))
	for principal, assignment := range stored {
		assignments[principal] = access.Assignment{Role: assignment.Role, Label: assignment.Label}
	}
	return assignments
}

func (b roleBook) Assign(principal string, assignment access.Assignment) error {
	_, err := b.store.SetRole(principal, assignment.Role, assignment.Label)
	return err
}

func (b roleBook) Withdraw(principal string) (bool, error) {
	return b.store.RemoveRole(principal)
}

func roleNeeds(reg *cli.Registry, messages *clitext.Messages, options Options, store *state.State) accesscmd.Needs {
	return accesscmd.Needs{
		Roles:    access.NewRoles(roleBook{store: store}),
		Mappings: access.NewMappings(store),
		Messages: messages,
		Language: options.live.Get,
		Verbs:    func() []authz.Verb { return pluginVerbs(reg.Index(), options.pluginWrites) },
	}
}

func pluginVerbs(index cli.CommandIndex, writes config.PluginWrites) []authz.Verb {
	verbs := index.Verbs()
	for i := range verbs {
		verbs[i] = pluginwrites.Apply(verbs[i], writes)
	}
	return verbs
}
