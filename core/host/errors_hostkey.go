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
	errHostKeyMismatch    = clitext.NewSentinel(clitext.HostFaultKeyMismatch, "the host key given does not match the one shown: nothing was registered")
	errHostKeyChanged     = clitext.NewSentinel(clitext.HostFaultKeyChanged, "the host key changed since it was confirmed: the host takes no session until its new key is trusted")
	errHostKeyPinMissing  = clitext.NewSentinel(clitext.HostFaultKeyPinMissing, "the host has a pinned key but its known_hosts file is missing: run `host trust` again")
	errHostFull           = clitext.NewSentinel(clitext.HostFaultHostFull, "the host is at its session limit")
	errHostWaitLimit      = clitext.NewSentinel(clitext.HostFaultWaitLimit, "the host stayed full past the wait limit")
	errProjectNotAllowed  = clitext.NewSentinel(clitext.HostFaultProjectDenied, "the project is not on the allowed list of the host")
	errProjectMissing     = clitext.NewSentinel(clitext.HostFaultProjectMissing, "the session names no project, and the host runs only the projects on its list")
	errMaxSessionsInvalid = clitext.NewSentinel(clitext.HostFaultMaxInvalid, "max-sessions must be a whole number, zero for no cap")
	errHostUnreachable    = clitext.NewSentinel(clitext.HostFaultUnreachable, "the host cannot be reached over ssh")
	errSetConflict        = clitext.NewSentinel(clitext.HostFaultSetConflict, "--allow-project and --allow-all-projects cannot be given together")
	errSetNothing         = clitext.NewSentinel(clitext.HostFaultSetNothing, "host set needs at least one change: --allow-project, --allow-all-projects, --max-sessions or --when-full")
	errHostKeyFormat      = clitext.NewSentinel(clitext.HostFaultKeyFormat, "the host key must be a SHA256 fingerprint, written as SHA256 then its digest")
	errProjectsEmpty      = clitext.NewSentinel(clitext.HostFaultProjectsEmpty, "--allow-project needs at least one project name, or pass --allow-all-projects to allow every project")
	errProjectsRequired   = clitext.NewSentinel(clitext.HostFaultProjectsRequired, "host add needs --allow-project or --allow-all-projects: say which projects the host may run")
	errProjectName        = clitext.NewSentinel(clitext.HostFaultProjectName, "a project name is not valid: letters, digits, _ . and - only, no comma")
)
