package host

import (
	"errors"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval/consent"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func sessionLifecycleCommands(hdl *manager.Handler, messages *clitext.Messages, lang languageSource, store *state.State, asked *consent.Broker, sessions *sessionTable, placer hostPlacer, sup supervisorRestarter, partDir string, moves *moveRuns, approvals *approvaldesk.Desk) ([]contracts.Command, error) {
	managed, err := hdl.SessionLifecycleCommands()
	if err != nil {
		return nil, err
	}
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	managed = append(
		managed,
		sessionInterruptVerb(name, messages, lang, sessions),
		sessionCompactVerb(name, messages, lang, store, sessions),
		sessionShellVerb(name, store, asked),
		sessionMoveCmd(name, messages, lang, store, placer, sessions, sup, partDir, moves, approvals),
	)
	if len(failures) > 0 {
		return nil, errors.Join(failures...)
	}
	return managed, nil
}
