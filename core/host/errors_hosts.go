package host

import (
	"fmt"

	"github.com/Herrscherd/herrscher/core/clitext"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

type gatewayEnvUnsupportedError struct {
	messages *clitext.Messages
	Model    string
}

func (e *gatewayEnvUnsupportedError) Error() string {
	if e == nil {
		return nilErrorText
	}
	return e.Phrase(e.messages, i18n.English)
}

func (e *gatewayEnvUnsupportedError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.For(lang).Text(clitext.RemoteGatewayEnvUnsupported, map[string]any{clitext.ParamModel: e.Model})
}

type lockHeldError struct {
	StatePath string
	Holder    string
}

func (e *lockHeldError) Error() string {
	return fmt.Sprintf(
		"another herrscher is already serving %s%s\n"+
			"Only one daemon may serve a state file: a second one answers every message a second time.\n"+
			"Stop the other one, or pass --state to serve a separate world.",
		e.StatePath, e.Holder,
	)
}

type unsafeTarMemberError struct {
	messages *clitext.Messages
	Member   string
	Root     string
	cause    error
}

func (e *unsafeTarMemberError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

func (e *unsafeTarMemberError) Error() string {
	if e == nil {
		return nilErrorText
	}
	return e.Phrase(e.messages, i18n.English)
}

func (e *unsafeTarMemberError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.For(lang).Text(clitext.RemoteUnsafeMember, map[string]any{clitext.ParamMember: e.Member, "Root": e.Root})
}

type noRemoteBackendError struct {
	Kind string
}

func (e *noRemoteBackendError) Error() string {
	return fmt.Sprintf("resolver: no remote backend announced for kind %q", e.Kind)
}

type remoteAccountError struct {
	messages *clitext.Messages
	Account  string
}

func (e *remoteAccountError) Error() string {
	if e == nil {
		return nilErrorText
	}
	return e.Phrase(e.messages, i18n.English)
}

func (e *remoteAccountError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.For(lang).Text(clitext.RemoteAccountUnsupported, map[string]any{"Account": e.Account})
}
