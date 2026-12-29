package connectioncmd

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/localized"
)

// ErrNeedsOperator refuses the connection commands to a caller below the operator.
var ErrNeedsOperator = localized.NewSentinel(clitext.HostFaultConnectionOperator, "herrscher: the connection verbs are run by the owner or the operator only; until a role is granted, only the local owner runs them")

var (
	errRefMissing   = localized.NewSentinel(clitext.HostFaultConnectionRefMissing, "herrscher: name the connection, for example `herrscher connection list` shows the identifiers")
	errLimit        = localized.NewSentinel(clitext.HostFaultConnectionLimit, "herrscher: the connection log limit must be a positive whole number")
	errLimitMaximum = localized.NewSentinel(clitext.HostFaultConnectionLimitMaximum, "herrscher: the connection log limit is capped: ask for a smaller number of calls")
	errTokenEmpty   = localized.NewSentinel(clitext.HostFaultConnectionBlankInput, "herrscher: the token is empty; paste the long-lived token printed by the setup command of the backend")
	errAuthConflict = localized.NewSentinel(clitext.HostFaultConnectionAuthConflict, "connection add: --subscription declares a subscription login, which stores no token: drop --token or --subscription")
	errShareTarget  = localized.NewSentinel(clitext.HostFaultConnectionShareTarget, "herrscher: a share names one person by identifier")
	errLevel        = localized.NewSentinel(clitext.HostFaultConnectionLevelUnknown, "herrscher: unknown level")
)

func (c commands) refusing(run runner) runner {
	return func(ctx context.Context, input command.Input) (contracts.Result, error) {
		res, err := run(ctx, input)
		return res, c.explained(ctx, err)
	}
}

func (c commands) explained(ctx context.Context, err error) error {
	for _, refusal := range []localized.SentinelError{connection.ErrRight, connection.ErrLogRight} {
		if errors.Is(err, refusal) {
			lang := clitext.CallerLanguage(ctx, c.Language)
			return &cli.AccessRefusedError{Reason: c.Messages.For(lang).Text(refusal.Key(), nil), Cause: err}
		}
	}
	return err
}
