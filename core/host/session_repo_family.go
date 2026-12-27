package host

import (
	"errors"
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/checkpoint/checkpointcmd"
	"github.com/Herrscherd/herrscher/core/internal/localreview/localreviewcmd"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/session/sessioncmd"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit/gitcmd"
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
	reviews := newLocalReviews(store)
	unknownSession := func(session string) error { return &roster.NotFoundError{Name: session} }
	checkouts, err := gitcmd.SessionCommands(gitcmd.Needs{
		Messages:       messages,
		Language:       lang,
		Sessions:       sessionCheckouts{store: store},
		UnknownSession: unknownSession,
		Review:         reviewOfCheckout(reviews),
		CommitLimit:    sessionGitLimit,
		PushLimit:      sessionRemoteLimit,
	})
	if err != nil {
		return nil, err
	}
	reviewed, err := localreviewcmd.SessionCommands(localreviewcmd.Needs{Messages: messages, Language: lang, Desk: reviews, UnknownSession: unknownSession})
	if err != nil {
		return nil, err
	}
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	backstage := sessioncmd.Backstage(name, newBackstage(store, partDir, sessions))
	if len(failures) > 0 {
		return nil, errors.Join(failures...)
	}
	return slices.Concat(checkouts, reviewed, []contracts.Command{backstage}, checkpoints), nil
}
