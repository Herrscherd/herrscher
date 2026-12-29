package host

import (
	"context"
	"errors"

	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/consent"
	"github.com/Herrscherd/herrscher/core/internal/session/sessioncmd"
	"github.com/Herrscherd/herrscher/core/internal/session/shell"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove/movecmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const shellToolName = "Bash"

func sessionLifecycleCommands(needs sessioncmd.LifecycleNeeds, messages *clitext.Messages, lang languageSource, store *state.State, asked *consent.Broker, sessions *sessionTable, mover movecmd.Mover) ([]command.Command, error) {
	managed, err := sessioncmd.LifecycleCommands(needs)
	if err != nil {
		return nil, err
	}
	var failures []error
	name := func(text string) command.Name { return cli.TreeName(text, &failures) }
	steering := steerNeeds(messages, lang, store, sessions)
	managed = append(
		managed,
		sessioncmd.Interrupt(name, steering),
		sessioncmd.Compact(name, steering),
		sessioncmd.Shell(name, sessioncmd.ShellNeeds{Messages: messages, Language: lang, Shell: sessionShell(store, asked), ApprovalWait: approval.MaxWait}),
		sessionMoveCmd(name, messages, lang, store, mover),
	)
	if len(failures) > 0 {
		return nil, errors.Join(failures...)
	}
	return managed, nil
}

func sessionShell(store *state.State, asked *consent.Broker) *shell.Shell {
	return shell.New(shell.Needs{
		Find: func(name string) (shell.Place, bool) {
			session, found := store.FindSession(name)
			return shell.Place{Dir: session.RunDir(), Remote: session.Host != ""}, found
		},
		Approve: func(ctx context.Context, name, commandLine string) (bool, string) {
			decision, reason := asked.Decide(ctx, name, approval.Request{Tool: shellToolName, Subject: commandLine})
			return decision == approval.Allow, reason
		},
	})
}
