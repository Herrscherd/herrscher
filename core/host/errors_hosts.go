package host

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Herrscherd/herrscher/core/clitext"

	contracts "github.com/Herrscherd/herrscher-contracts"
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

type hostNeedsSSHError struct {
	Name    string
	Setting string
}

func (e *hostNeedsSSHError) Error() string {
	return fmt.Sprintf("host %q needs an ssh target, e.g. --ssh me@%s", e.Name, e.Name)
}

func (e *hostNeedsSSHError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeSettingMissing, Args: []contracts.Arg{contracts.Text("Settings", e.Setting)}}
}

type hostWorkspaceError struct {
	Name      string
	Workspace string
}

func (e *hostWorkspaceError) Error() string {
	return fmt.Sprintf("host %q needs an absolute workspace path, got %q", e.Name, e.Workspace)
}

func (e *hostWorkspaceError) Notice() contracts.Notice {
	return fieldRefusalError{field: paramWorkspace, value: e.Workspace}.Notice()
}

type hostExistsError struct {
	Name string
}

func (e *hostExistsError) Error() string {
	return fmt.Sprintf("a host named %q already exists (remove it first, or run `host provision %s`)", e.Name, e.Name)
}

func (e *hostExistsError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeHostExists, Args: []contracts.Arg{contracts.Text("Name", e.Name)}}
}

type hostNotProvisionedError struct {
	Name string
}

func (e *hostNotProvisionedError) Error() string {
	return fmt.Sprintf("host %q is not provisioned: run `host provision %s`", e.Name, e.Name)
}

type hostNameRequiredError struct {
	Verb  string
	Known string
}

func (e *hostNameRequiredError) Error() string {
	if e == nil {
		return nilErrorText
	}
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

func (e *hostNameRequiredError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	if e.Verb == "" {
		return messages.For(lang).Text(clitext.HostNameRequiredPlain, map[string]any{clitext.ParamKnown: e.Known})
	}
	return messages.For(lang).Text(clitext.HostNameRequired, map[string]any{"Verb": e.Verb, clitext.ParamKnown: e.Known})
}

type hostNotFoundError struct {
	Name  string
	Known string
}

func (e *hostNotFoundError) Error() string {
	if e == nil {
		return nilErrorText
	}
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

func (e *hostNotFoundError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	if e.Known == "" {
		return messages.For(lang).Text(clitext.HostNotFoundNone, map[string]any{clitext.ParamName: e.Name})
	}
	return messages.For(lang).Text(clitext.HostNotFound, map[string]any{clitext.ParamName: e.Name, clitext.ParamKnown: e.Known})
}

type hostCarriesError struct {
	Name     string
	Sessions []string
}

func (e *hostCarriesError) Error() string {
	if e == nil {
		return nilErrorText
	}
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

func (e *hostCarriesError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	commands := make([]string, 0, len(e.Sessions))
	for _, session := range e.Sessions {
		commands = append(commands, "  herrscher session close --name "+session)
	}
	return messages.For(lang).Text(clitext.HostCarries, map[string]any{clitext.ParamName: e.Name, "Commands": strings.Join(commands, "\n")})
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

type remoteStepError struct {
	Step  string
	Where string
	Msg   string
	Cause error
}

func (e *remoteStepError) Error() string {
	return fmt.Sprintf("%s on %s: %s", e.Step, e.Where, e.Msg)
}

func (e *remoteStepError) Unwrap() error { return e.Cause }

type copyError struct {
	Where string
	Msg   string
	Cause error
}

func (e *copyError) Error() string {
	return fmt.Sprintf("copy herrscher to %s: %s", e.Where, e.Msg)
}

func (e *copyError) Unwrap() error { return e.Cause }

type platformUnreadableError struct {
	Output string
}

func (e *platformUnreadableError) Error() string {
	return fmt.Sprintf("cannot read the host platform from %q", e.Output)
}

type unsupportedOSError struct {
	OS string
}

func (e *unsupportedOSError) Error() string {
	return fmt.Sprintf("unsupported remote OS %q (linux and darwin only)", e.OS)
}

type unsupportedArchError struct {
	Arch string
}

func (e *unsupportedArchError) Error() string {
	return fmt.Sprintf("unsupported remote architecture %q (x86_64 and aarch64 only)", e.Arch)
}

type noSourceCheckoutError struct {
	Host string
}

func (e *noSourceCheckoutError) Error() string {
	return fmt.Sprintf("no source checkout configured, so there is no binary to build for %s: run `set source <path>` first", e.Host)
}

type remoteHomeUnresolvedError struct {
	Host string
}

func (e *remoteHomeUnresolvedError) Error() string {
	return e.Host + ": cannot resolve the remote home directory"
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
