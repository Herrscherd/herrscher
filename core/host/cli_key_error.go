package host

import (
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

type cliKeyError struct {
	messages *clitext.Messages
	key      clitext.Key
	params   clitext.Params
	cause    error
}

func (e *cliKeyError) Error() string {
	text, err := e.messages.Text(i18n.English, e.key, e.params)
	if err != nil {
		return err.Error()
	}
	return text
}

func (e *cliKeyError) Unwrap() error {
	return e.cause
}

func (e *cliKeyError) render(_ *hostMessages, lang i18n.Language) string {
	text, err := e.messages.Text(lang, e.key, e.params)
	if err != nil {
		return err.Error()
	}
	return text
}
