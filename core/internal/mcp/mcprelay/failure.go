package mcprelay

import (
	"fmt"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

type failureError struct {
	kind  localized.SentinelError
	cause error
}

func (e *failureError) Error() string {
	return fmt.Sprintf("%v: %v", e.kind, e.cause)
}

func (e *failureError) Unwrap() []error {
	return []error{e.kind, e.cause}
}

func (e *failureError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.CausedText(lang, e.cause, e.kind.Key(), nil)
}
