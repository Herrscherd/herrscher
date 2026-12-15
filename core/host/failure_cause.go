package host

import (
	"errors"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
)

type failureCause struct {
	cause error
	key   clitext.Key
}

func localizeFailure(messages *clitext.Messages, language i18n.Language, params clitext.Params, err error, causes []failureCause) error {
	if failure := messages.GitRefusalFailure(language, err); failure != nil {
		return failure
	}
	for _, known := range causes {
		if errors.Is(err, known.cause) {
			return messages.Failure(language, err, known.key, params)
		}
	}
	return err
}
