package host

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

// LocalizeError returns err written in lang, from the texts its own package carries and from the faults of the packages that sit below the catalog.
func LocalizeError(messages *clitext.Messages, lang i18n.Language, err error) error {
	if err == nil {
		return nil
	}
	resolved := i18n.Resolve(lang)
	text, translated := messages.ErrorText(resolved, err)
	text, foreign := translateForeignFaults(messages, resolved, text, err)
	if !translated && !foreign {
		return err
	}
	return cli.Phrase(text, err)
}

func errorText(messages *clitext.Messages, lang i18n.Language, err error) string {
	text, _ := messages.ErrorText(i18n.Resolve(lang), err)
	return text
}

func localizeCommandErrors(messages *clitext.Messages, reg *cli.Registry, store *state.State, live *operatorLanguage) {
	reg.Intercept(nil, func(facts contracts.Facts, next cli.Runner) cli.Runner {
		return func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			res, err := next(ctx, input)
			return res, LocalizeError(messages, commandErrorLanguage(store, live.Get(), input, facts.SessionParam), err)
		}
	})
}

func commandErrorLanguage(store *state.State, operator i18n.Language, input contracts.Input, sessionParam string) i18n.Language {
	if sessionParam == "" {
		return operator
	}
	name := input.Get(sessionParam)
	if name == "" {
		return operator
	}
	return namedSessionLanguage(store, name, operator)
}
