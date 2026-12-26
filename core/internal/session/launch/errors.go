package launch

import (
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	// ErrAccountVendor is returned when an account or a connection is requested for a session whose provider cannot be determined.
	ErrAccountVendor = localized.CauseError("no backend vendor is known for this session: pass --vendor, or set HERRSCHER_BACKEND")
	// ErrAccountConnection is returned when a session names both an account and a connection.
	ErrAccountConnection = localized.CauseError("a session takes either an account (a subscription) or a connection (an API key), not both; drop one of them")
	// ErrConflictingAgent is returned when a session names an agent and asks for none.
	ErrConflictingAgent = localized.NewSentinel(clitext.HostErrConflictingAgent, "no-agent and agent contradict each other: one leaves the session without an agent, the other names one")
	// ErrExplicitCmdRefused is returned when a session names a command while the daemon only runs its catalogue.
	ErrExplicitCmdRefused = &catalogOnlyError{text: "an explicit cmd is refused under the gateway-only route policy: it bypasses the model catalog; select a model instead", code: contracts.CodeExplicitCmdRefused}
	// ErrModelRequired is returned when a session names no model while the daemon only runs its catalogue.
	ErrModelRequired = &catalogOnlyError{text: "a model is required under the gateway-only route policy: without one the session would spawn on this machine's own vendor login", code: contracts.CodeModelRequired}
	// ErrVendorNotInstalled is returned when a switch names a provider this host does not have.
	ErrVendorNotInstalled = localized.NewSentinel(clitext.HostFaultVendorNotInstalled, "the provider is not installed on this host: install its backend first")
	// ErrSwitchSameRuntime is returned when a switch names the provider and command the session already runs.
	ErrSwitchSameRuntime = localized.NewSentinel(clitext.HostFaultSwitchSameRuntime, "the session already runs on this provider with this command: name another provider or another command to switch it")
)

type catalogOnlyError struct {
	text string
	code contracts.Code
}

func (e *catalogOnlyError) Error() string {
	return e.text
}

func (e *catalogOnlyError) Notice() contracts.Notice {
	return contracts.Notice{Code: e.code}
}

// BackendDisabledError refuses a new session on a backend the configuration disables.
type BackendDisabledError struct {
	Vendor string
}

// Error says the refusal in English.
func (e *BackendDisabledError) Error() string {
	return fmt.Sprintf("backend %q is disabled in the configuration; run: %s", e.Vendor, e.command())
}

// Phrase says the refusal in the language of the reader.
func (e *BackendDisabledError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.For(lang).Text(clitext.ModelBackendDisabled, clitext.Params{clitext.ParamVendor: e.Vendor, clitext.ParamCommand: e.command()})
}

func (e *BackendDisabledError) command() string {
	return "herrscher config set " + config.BackendEnabledKey(e.Vendor) + " true"
}

type refusalError struct {
	kind   error
	cause  error
	key    clitext.Key
	params clitext.Params
}

func (e *refusalError) Error() string {
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

func (e *refusalError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.CausedText(lang, e.cause, e.key, e.params)
}

func (e *refusalError) Unwrap() []error {
	var branches []error
	for _, branch := range []error{e.cause, e.kind} {
		if branch != nil {
			branches = append(branches, branch)
		}
	}
	return branches
}
