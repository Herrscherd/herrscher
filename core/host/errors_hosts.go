package host

import (
	"errors"
	"fmt"

	"github.com/Herrscherd/herrscher/core/clitext"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/internal/instanceid"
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

type hostNotProvisionedError struct {
	Name string
}

func (e *hostNotProvisionedError) Error() string {
	return fmt.Sprintf("host %q is not provisioned: run `host provision %s`", e.Name, e.Name)
}

type hostVersionMismatchError struct {
	Name string
	Have string
	Want string
}

func (e *hostVersionMismatchError) Error() string {
	return fmt.Sprintf("host %q runs herrscher %s but this daemon builds %s: run `host provision %s`", e.Name, e.Have, e.Want, e.Name)
}

type originReadError struct {
	Dir string
	Msg string
}

func (e *originReadError) Error() string {
	return fmt.Sprintf("read origin of %s: %s", e.Dir, e.Msg)
}

type noOriginError struct {
	Dir string
}

func (e *noOriginError) Error() string {
	return e.Dir + " has no origin remote"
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

type instanceIDMismatchError struct {
	messages *clitext.Messages
	Have     string
	Want     string
	Sessions int

	sourceKey clitext.Key
	remedyKey clitext.Key
}

func (e *instanceIDMismatchError) Error() string {
	if e == nil {
		return nilErrorText
	}
	return e.Phrase(e.messages, i18n.English)
}

func (e *instanceIDMismatchError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	var key clitext.Key = clitext.ServeInstanceIDMismatch
	if e.Sessions == 0 {
		key = clitext.ServeInstanceIDMismatchUnused
	}
	sourceKey := e.sourceKey
	if sourceKey == "" {
		sourceKey = idRequest{instance: IDSetting{Value: e.Want}}.requestKey()
	}
	remedyKey := e.remedyKey
	if remedyKey == "" {
		remedyKey = idRequest{}.remedyKey()
	}
	remedy := messages.For(lang).Text(remedyKey, map[string]any{"Have": e.Have})
	return messages.For(lang).Text(key, map[string]any{"Have": e.Have, "Want": e.Want, clitext.ParamSource: messages.For(lang).Text(sourceKey, nil), "Remedy": remedy})
}

type requestedInstanceInvalidError struct {
	messages  *clitext.Messages
	invalid   *instanceid.InvalidIDError
	sourceKey clitext.Key
}

func requestedIDError(messages *clitext.Messages, ids idRequest, err error) error {
	invalid, ok := errors.AsType[*instanceid.InvalidIDError](err)
	if !ok {
		return err
	}
	return &requestedInstanceInvalidError{messages: messages, invalid: invalid, sourceKey: ids.requestKey()}
}

func (e *requestedInstanceInvalidError) Error() string {
	if e == nil {
		return nilErrorText
	}
	return e.Phrase(e.messages, i18n.English)
}

func (e *requestedInstanceInvalidError) Unwrap() error {
	return e.invalid
}

func (e *requestedInstanceInvalidError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	source := messages.For(lang).Text(e.sourceKey, nil)
	if e.invalid.Owner {
		return messages.For(lang).Text(clitext.ServeInstanceIDInvalidOwner, map[string]any{"Value": e.invalid.Value, "Derived": e.invalid.Derived, clitext.ParamSource: source})
	}
	return messages.For(lang).Text(clitext.ServeInstanceIDInvalid, map[string]any{"Value": e.invalid.Value, clitext.ParamSource: source})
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
