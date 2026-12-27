package memorylink

import (
	"errors"
	"strings"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	transport "github.com/Herrscherd/herrscher-transport"

	"github.com/Herrscherd/herrscher/core/clitext"
)

// ExplainTLS gives the TLS settings errors of the transport a text in every language. Any other error comes back as it is.
func ExplainTLS(err error) error {
	if half, partial := errors.AsType[*transport.TLSHalfConfiguredError](err); partial {
		return &partialTLSError{cause: half}
	}
	if refused, unusable := errors.AsType[*transport.CAFileError](err); unusable {
		return &unusableCAError{cause: refused}
	}
	return err
}

type partialTLSError struct {
	cause *transport.TLSHalfConfiguredError
}

func (e *partialTLSError) Error() string { return e.cause.Error() }

func (e *partialTLSError) Unwrap() error { return e.cause }

func (e *partialTLSError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.For(lang).Text(clitext.HostFaultTLSPartial, clitext.Params{clitext.ParamSettings: strings.Join(e.cause.Missing, ", ")})
}

type unusableCAError struct {
	cause *transport.CAFileError
}

func (e *unusableCAError) Error() string { return e.cause.Error() }

func (e *unusableCAError) Unwrap() error { return e.cause }

func (e *unusableCAError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.For(lang).Text(clitext.HostFaultTLSCAFile, clitext.Params{clitext.ParamFile: e.cause.File})
}
