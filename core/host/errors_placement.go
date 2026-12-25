package host

import (
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	errHostKeyChanged    = localized.NewSentinel(clitext.HostFaultKeyChanged, "the host key changed since it was confirmed: the host takes no session until its new key is trusted")
	errHostWaitLimit     = localized.NewSentinel(clitext.HostFaultWaitLimit, "the host stayed full past the wait limit")
	errProjectNotAllowed = localized.NewSentinel(clitext.HostFaultProjectDenied, "the project is not on the allowed list of the host")
	errProjectMissing    = localized.NewSentinel(clitext.HostFaultProjectMissing, "the session names no project, and the host runs only the projects on its list")
	errProjectRoleTooLow = localized.NewSentinel(clitext.HostFaultProjectRole, "the person's role in the session's project is too low to move the session")
	errProjectHostDenied = localized.NewSentinel(clitext.HostFaultProjectHost, "the destination is not a host of the session's project")
	errHostUnreachable   = localized.NewSentinel(clitext.HostFaultUnreachable, "the host cannot be reached over ssh")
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
