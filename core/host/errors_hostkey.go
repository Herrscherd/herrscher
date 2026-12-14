package host

import (
	"github.com/Herrscherd/herrscher/core/clitext"
)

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
	errHostKeyMismatch    = clitext.NewMessageError(clitext.HostFaultKeyMismatch)
	errHostKeyChanged     = clitext.NewMessageError(clitext.HostFaultKeyChanged)
	errHostKeyPinMissing  = clitext.NewMessageError(clitext.HostFaultKeyPinMissing)
	errHostFull           = clitext.NewMessageError(clitext.HostFaultHostFull)
	errHostWaitLimit      = clitext.NewMessageError(clitext.HostFaultWaitLimit)
	errProjectNotAllowed  = clitext.NewMessageError(clitext.HostFaultProjectDenied)
	errProjectMissing     = clitext.NewMessageError(clitext.HostFaultProjectMissing)
	errProjectRoleTooLow  = clitext.NewMessageError(clitext.HostFaultProjectRole)
	errProjectHostDenied  = clitext.NewMessageError(clitext.HostFaultProjectHost)
	errMaxSessionsInvalid = clitext.NewMessageError(clitext.HostFaultMaxInvalid)
	errHostUnreachable    = clitext.NewMessageError(clitext.HostFaultUnreachable)
	errSetConflict        = clitext.NewMessageError(clitext.HostFaultSetConflict)
	errSetNothing         = clitext.NewMessageError(clitext.HostFaultSetNothing)
	errHostKeyFormat      = clitext.NewMessageError(clitext.HostFaultKeyFormat)
	errProjectsEmpty      = clitext.NewMessageError(clitext.HostFaultProjectsEmpty)
	errProjectsRequired   = clitext.NewMessageError(clitext.HostFaultProjectsRequired)
	errProjectName        = clitext.NewMessageError(clitext.HostFaultProjectName)
)
