package host

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/errortext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func localizeCommandErrors(messages *clitext.Messages, reg *cli.Registry, store *state.State, live *operatorLanguage) {
	reg.Intercept(nil, func(facts command.Facts, next cli.Runner) cli.Runner {
		return func(ctx context.Context, input command.Input) (contracts.Result, error) {
			res, err := next(ctx, input)
			return res, errortext.Localize(messages, commandErrorLanguage(store, live.Get(), input, facts.SessionParam), err)
		}
	})
}

func commandErrorLanguage(store *state.State, operator i18n.Language, input command.Input, sessionParam string) i18n.Language {
	if sessionParam == "" {
		return operator
	}
	name := input.Get(sessionParam)
	if name == "" {
		return operator
	}
	return namedSessionLanguage(store, name, operator)
}
