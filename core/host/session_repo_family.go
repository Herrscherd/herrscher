package host

import (
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func sessionRepoCommands(cliMessages *clitext.Messages, lang languageSource, store *state.State, partDir string, sessions *sessionTable, models *ModelDiscovery) ([]contracts.Command, error) {
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	commands := []contracts.Command{
		sessionGitVerb(name, cliMessages, lang, store).Role(contracts.RoleOperator).Stewards(contracts.SessionAll),
		sessionCommitVerb(name, cliMessages, lang, store).Role(contracts.RoleOperator).Stewards(contracts.SessionAll),
		sessionCommitsVerb(name, cliMessages, lang, store).Stewards(contracts.SessionAll),
		sessionChangesVerb(name, cliMessages, lang, store).Stewards(contracts.SessionAll),
		sessionPushVerb(name, cliMessages, lang, store).Role(contracts.RoleOperator).Stewards(contracts.SessionAll),
		sessionRevertVerb(name, cliMessages, lang, store).Role(contracts.RoleOperator).Stewards(contracts.SessionAll),
		checkpointsVerb(name, cliMessages, lang, store, &sessions.checkpoints).Stewards(contracts.SessionAll),
		rewindVerb(name, sessions.messages, cliMessages, lang, store, sessions, models).Role(contracts.RoleOperator).Stewards(contracts.SessionAll),
		undoVerb(name, sessions.messages, cliMessages, lang, store, sessions).Role(contracts.RoleOperator).Stewards(contracts.SessionAll),
		forkVerb(name).Role(contracts.RoleOperator).Stewards(contracts.SessionAll),
		backstageVerb(name, store, partDir, sessions),
	}
	if len(failures) > 0 {
		return nil, errors.Join(failures...)
	}
	return commands, nil
}
