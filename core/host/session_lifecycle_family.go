package host

import (
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval/consent"
	"github.com/Herrscherd/herrscher/core/internal/session/sessioncmd"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove/movecmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func sessionLifecycleCommands(needs sessioncmd.LifecycleNeeds, messages *clitext.Messages, lang languageSource, store *state.State, asked *consent.Broker, sessions *sessionTable, mover movecmd.Mover) ([]contracts.Command, error) {
	managed, err := sessioncmd.LifecycleCommands(needs)
	if err != nil {
		return nil, err
	}
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	steering := steerNeeds(messages, lang, store, sessions)
	managed = append(
		managed,
		sessioncmd.Interrupt(name, steering),
		sessioncmd.Compact(name, steering),
		sessionShellVerb(name, store, asked),
		sessionMoveCmd(name, messages, lang, store, mover),
	)
	if len(failures) > 0 {
		return nil, errors.Join(failures...)
	}
	return managed, nil
}
