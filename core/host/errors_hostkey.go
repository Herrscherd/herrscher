package host

import (
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/localized"
)

type fieldRefusalError struct {
	field string
	value string
	cause error
}

func (e fieldRefusalError) Error() string { return e.cause.Error() }

func (e fieldRefusalError) Unwrap() error { return e.cause }

type unreachableRefusalError struct {
	cause error
}

func (e unreachableRefusalError) Error() string { return e.cause.Error() }

func (e unreachableRefusalError) Unwrap() error { return e.cause }

func (e unreachableRefusalError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeHealthUnreachable, Args: []contracts.Arg{contracts.Text("Reason", e.cause.Error())}}
}

func (e fieldRefusalError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeInvalidValue, Args: []contracts.Arg{contracts.Text("Field", e.field), contracts.Text("Value", e.value)}}
}

type stepFailureError struct {
	code  contracts.Code
	args  []contracts.Arg
	cause error
}

func (e stepFailureError) Error() string { return e.cause.Error() }

func (e stepFailureError) Unwrap() error { return e.cause }

func (e stepFailureError) Notice() contracts.Notice {
	return contracts.Notice{Code: e.code, Args: e.args}
}

func hostStepFailure(code contracts.Code, host string, cause error) stepFailureError {
	return stepFailureError{code: code, args: []contracts.Arg{contracts.Text("Host", host), contracts.Text("Reason", cause.Error())}, cause: cause}
}

func hostKeyStrengthFailure(host string, cause error) error {
	if errors.Is(cause, runner.ErrRSAKeyTooShort) {
		return stepFailureError{code: contracts.CodeHostKeyWeak, args: []contracts.Arg{contracts.Text("Host", host)}, cause: cause}
	}
	return cause
}

func givenKeyFailure(host, given string, cause error) error {
	if errors.Is(cause, errHostKeyFormat) {
		return fieldRefusalError{field: paramHostKey, value: given, cause: cause}
	}
	return stepFailureError{code: contracts.CodeHostKeyMismatch, args: []contracts.Arg{contracts.Text("Host", host)}, cause: cause}
}

func knownHostsStepFailure(path string, cause error) stepFailureError {
	return stepFailureError{code: contracts.CodeHostKeyStoreFailed, args: []contracts.Arg{contracts.Text("Path", path), contracts.Text("Reason", cause.Error())}, cause: cause}
}

type hostDetailError struct {
	cause  error
	detail string
}

func (e *hostDetailError) Error() string {
	return e.cause.Error() + ": " + e.detail
}

func (e *hostDetailError) Unwrap() error {
	return e.cause
}

func withDetail(cause error, detail string) error {
	return &hostDetailError{cause: cause, detail: detail}
}

var (
	errHostKeyMismatch      = localized.NewSentinel(clitext.HostFaultKeyMismatch, "the host key given does not match the one shown: nothing was registered")
	errHostKeyChanged       = localized.NewSentinel(clitext.HostFaultKeyChanged, "the host key changed since it was confirmed: the host takes no session until its new key is trusted")
	errHostKeyPinMissing    = localized.NewSentinel(clitext.HostFaultKeyPinMissing, "the host has no pinned key or no known_hosts file: run `host trust` again")
	errHostFull             = localized.NewSentinel(clitext.HostFaultHostFull, "the host is at its session limit")
	errHostWaitLimit        = localized.NewSentinel(clitext.HostFaultWaitLimit, "the host stayed full past the wait limit")
	errProjectNotAllowed    = localized.NewSentinel(clitext.HostFaultProjectDenied, "the project is not on the allowed list of the host")
	errProjectMissing       = localized.NewSentinel(clitext.HostFaultProjectMissing, "the session names no project, and the host runs only the projects on its list")
	errProjectRoleTooLow    = localized.NewSentinel(clitext.HostFaultProjectRole, "the person's role in the session's project is too low to move the session")
	errProjectHostDenied    = localized.NewSentinel(clitext.HostFaultProjectHost, "the destination is not a host of the session's project")
	errMaxSessionsInvalid   = localized.NewSentinel(clitext.HostFaultMaxInvalid, "max-sessions must be a whole number, zero for no cap")
	errHostUnreachable      = localized.NewSentinel(clitext.HostFaultUnreachable, "the host cannot be reached over ssh")
	errStepTimedOut         = localized.NewSentinel(clitext.HostFaultTimedOut, "timed out")
	errSetConflict          = localized.NewSentinel(clitext.HostFaultSetConflict, "--allow-project and --allow-all-projects cannot be given together")
	errSetNothing           = localized.NewSentinel(clitext.HostFaultSetNothing, "host set needs at least one change: --allow-project, --allow-all-projects, --max-sessions or --when-full")
	errHostKeyFormat        = localized.NewSentinel(clitext.HostFaultKeyFormat, "the host key must be a SHA256 fingerprint, written as SHA256 then its digest")
	errProjectsEmpty        = localized.NewSentinel(clitext.HostFaultProjectsEmpty, "--allow-project needs at least one project name, or pass --allow-all-projects to allow every project")
	errProjectsRequired     = localized.NewSentinel(clitext.HostFaultProjectsRequired, "host add needs --allow-project or --allow-all-projects: say which projects the host may run")
	errProjectName          = localized.NewSentinel(clitext.HostFaultProjectName, "a project name is not valid: letters, digits, _ . and - only, no comma")
	errEphemeralNeeded      = localized.NewSentinel(clitext.HostFaultEphemeralNeeded, "--hourly-price and --start-at need an ephemeral host: pass --ephemeral true")
	errEphemeralInvalid     = localized.NewSentinel(clitext.HostFaultEphemeralInvalid, "--ephemeral must be true or false")
	errCurrencyWithoutPrice = localized.NewSentinel(clitext.HostFaultCurrencyWithoutPrice, "--currency needs an hourly price: pass --hourly-price with it")
	errStartAtInvalid       = localized.NewSentinel(clitext.HostFaultStartAtInvalid, "--start-at must be an RFC 3339 time, such as 2026-12-22T09:00:00Z")
	errSSHTargetDash        = localized.NewSentinel(clitext.HostFaultSSHTargetDash, "the ssh target must not start with a dash, or ssh would read it as an option")
)
