package host

import (
	"errors"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv"
)

type failureCause struct {
	cause error
	key   clitext.Key
}

func gitRefusalFailures() []failureCause {
	return []failureCause{
		{gitenv.WorktreeRedirectError{}, clitext.GitWorktreeRefused},
	}
}

func localizeFailure(messages *clitext.Messages, language i18n.Language, params clitext.Params, err error, causes []failureCause) error {
	for _, known := range causes {
		if errors.Is(err, known.cause) {
			return messages.Failure(language, err, known.key, params)
		}
	}
	return err
}
