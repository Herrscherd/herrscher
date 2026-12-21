package host

import (
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func sessionRepoFamilyNode(cliMessages *clitext.Messages, lang languageSource, store *state.State, sessions *sessionTable, models *ModelDiscovery) (contracts.FamilyNode, error) {
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	node := contracts.Family(
		name(nsSession), contracts.RoleOperator,
		sessionGitVerb(name, cliMessages, lang, store),
		sessionCommitVerb(name, cliMessages, lang, store),
		sessionCommitsVerb(name, cliMessages, lang, store),
		sessionChangesVerb(name, cliMessages, lang, store),
		sessionPushVerb(name, cliMessages, lang, store),
		sessionRevertVerb(name, cliMessages, lang, store),
		checkpointsVerb(name, cliMessages, lang, store, &sessions.checkpoints),
		rewindVerb(name, sessions.messages, cliMessages, lang, store, sessions, models),
		undoVerb(name, sessions.messages, cliMessages, lang, store, sessions),
		forkVerb(name),
	).Stewards(contracts.SessionAll).Daemon(contracts.DaemonIfRunning)
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func addSessionRepoVerbs(reg *cli.Registry, cliMessages *clitext.Messages, lang languageSource, store *state.State, sessions *sessionTable, models *ModelDiscovery) error {
	node, err := sessionRepoFamilyNode(cliMessages, lang, store, sessions, models)
	if err != nil {
		return err
	}
	return mountNative(reg, node)
}
