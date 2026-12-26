package host

import (
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/checkpoint/checkpointcmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

func sessionRepoCommands(messages *clitext.Messages, lang languageSource, store *state.State, partDir string, sessions *sessionTable, models *modelcatalog.Discovery) ([]contracts.Command, error) {
	checkpoints, err := checkpointcmd.SessionCommands(checkpointcmd.Needs{
		Messages:    sessions.messages,
		Desk:        newRewindDesk(store, sessions, models),
		Language:    languageOfSessions(store, lang),
		RewindLimit: sessionGitLimit,
		ForkLimit:   sessionSpawnLimit,
	})
	if err != nil {
		return nil, err
	}
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	commands := []contracts.Command{
		sessionGitVerb(name, messages, lang, store).Role(contracts.RoleOperator).Stewards(contracts.SessionAll),
		sessionCommitVerb(name, messages, lang, store).Role(contracts.RoleOperator).Stewards(contracts.SessionAll),
		sessionCommitsVerb(name, messages, lang, store).Stewards(contracts.SessionAll),
		sessionChangesVerb(name, messages, lang, store).Stewards(contracts.SessionAll),
		sessionPreReviewVerb(name, messages, lang, store).Role(contracts.RoleOperator).Stewards(contracts.SessionAll),
		sessionCommentGroup(name, messages, lang, store),
		sessionFilesVerb(name, messages, lang, store).Stewards(contracts.SessionAll),
		sessionPushVerb(name, messages, lang, store).Role(contracts.RoleOperator).Stewards(contracts.SessionAll),
		sessionRevertVerb(name, messages, lang, store).Role(contracts.RoleOperator).Stewards(contracts.SessionAll),
		backstageVerb(name, store, partDir, sessions),
	}
	if len(failures) > 0 {
		return nil, errors.Join(failures...)
	}
	return append(commands, checkpoints...), nil
}
