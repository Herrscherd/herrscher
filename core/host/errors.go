package host

import (
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

// ErrStateLockBusy reports a command that writes the state under its lock while another process holds that lock and no daemon answered.
var ErrStateLockBusy = localized.NewSentinel(clitext.HostFaultStateLockBusy, "the state lock is held by another process (a daemon starting, or another herrscher command) and no daemon answered on the command socket: retry in a moment")

var (
	errDaemonRequired      = localized.NewSentinel(clitext.HostFaultDaemonRequired, "this command needs the running herrscher daemon, and none answered on the command socket")
	errSeedArchivedSession = localized.NewSentinel(clitext.HostFaultSeedArchivedSession, "seed refused: the session is archived")
)

const nilErrorText = "<nil>"

// NotFoundError reports that no entity of Kind is registered under Name.
type NotFoundError struct {
	Kind string
	Name string
}

func (e *NotFoundError) Error() string {
	return fmt.Sprintf("no %s named %q", e.Kind, e.Name)
}

// Notice returns the notice that renders NotFoundError in the caller's language.
func (e *NotFoundError) Notice() contracts.Notice {
	switch e.Kind {
	case kindSession:
		return clitext.NamedNotice(contracts.CodeSessionNotFound, e.Name)
	case kindAgent:
		return clitext.NamedNotice(contracts.CodeAgentNotFound, e.Name)
	}
	return contracts.Notice{Code: contracts.CodeEntityNotFound, Args: []contracts.Arg{contracts.Text("Kind", e.Kind), contracts.Text("Name", e.Name)}}
}

// UnknownError reports that Name is not a known entity of Kind.
type UnknownError struct {
	Kind string
	Name string
}

func (e *UnknownError) Error() string {
	return fmt.Sprintf("unknown %s %q", e.Kind, e.Name)
}

// Notice returns the notice that renders UnknownError in the caller's language.
func (e *UnknownError) Notice() contracts.Notice {
	if e.Kind == kindAgent {
		return clitext.NamedNotice(contracts.CodeUnknownAgent, e.Name)
	}
	return contracts.Notice{Code: contracts.CodeEntityUnknown, Args: []contracts.Arg{contracts.Text("Kind", e.Kind), contracts.Text("Name", e.Name)}}
}

type pluginRefusedError struct {
	Kind   string
	Reason error
}

func (e *pluginRefusedError) Error() string {
	if e == nil {
		return nilErrorText
	}
	return fmt.Sprintf("plugin %q refused: %v", e.Kind, e.Reason)
}

func (e *pluginRefusedError) Unwrap() error {
	return e.Reason
}

func (e *pluginRefusedError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.For(lang).Text(clitext.PluginRefused, map[string]any{clitext.ParamName: e.Kind, clitext.ParamReason: e.Reason.Error()})
}

type pluginKindReservedError struct {
	messages *clitext.Messages
	Kind     string
}

func (e *pluginKindReservedError) Error() string {
	if e == nil {
		return nilErrorText
	}
	return e.Phrase(e.messages, i18n.English)
}

func (e *pluginKindReservedError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.For(lang).Text(clitext.PluginKindReserved, map[string]any{clitext.ParamName: e.Kind})
}

type pluginKindClaimedError struct {
	messages *clitext.Messages
	Kind     string
}

func (e *pluginKindClaimedError) Error() string {
	if e == nil {
		return nilErrorText
	}
	return e.Phrase(e.messages, i18n.English)
}

func (e *pluginKindClaimedError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.For(lang).Text(clitext.PluginKindClaimedByConnector, map[string]any{clitext.ParamName: e.Kind})
}

type pluginMemoryFamilyError struct {
	messages *clitext.Messages
	Path     string
	Families string
}

func (e *pluginMemoryFamilyError) Error() string {
	if e == nil {
		return nilErrorText
	}
	return e.Phrase(e.messages, i18n.English)
}

func (e *pluginMemoryFamilyError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.For(lang).Text(clitext.PluginMemoryFamilyClosed, map[string]any{clitext.ParamVaultPath: e.Path, clitext.ParamFamilies: e.Families})
}
