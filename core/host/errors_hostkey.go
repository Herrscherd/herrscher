package host

import "errors"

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
	errHostKeyMismatch    = errors.New("the host key given does not match the one shown: nothing was registered")
	errHostKeyChanged     = errors.New("the host key changed since it was confirmed: the host takes no session until its new key is trusted")
	errHostKeyPinMissing  = errors.New("the host has a pinned key but its known_hosts file is missing: run `host trust` again")
	errHostFull           = errors.New("the host is at its session limit")
	errHostWaitLimit      = errors.New("the host stayed full past the wait limit")
	errProjectNotAllowed  = errors.New("the project is not on the allowed list of the host")
	errProjectMissing     = errors.New("the session names no project, and the host runs only the projects on its list")
	errProjectRoleTooLow  = errors.New("the person's role in the session's project is too low to move the session")
	errProjectHostDenied  = errors.New("the destination is not a host of the session's project")
	errMaxSessionsInvalid = errors.New("max-sessions must be a whole number, zero for no cap")
	errHostUnreachable    = errors.New("the host cannot be reached over ssh")
	errSetConflict        = errors.New("--allow-project and --allow-all-projects cannot be given together")
	errSetNothing         = errors.New("host set needs at least one change: --allow-project, --allow-all-projects, --max-sessions or --when-full")
	errHostKeyFormat      = errors.New("the host key must be a SHA256 fingerprint, written as SHA256 then its digest")
	errProjectsEmpty      = errors.New("--allow-project needs at least one project name, or pass --allow-all-projects to allow every project")
	errProjectsRequired   = errors.New("host add needs --allow-project or --allow-all-projects: say which projects the host may run")
	errProjectName        = errors.New("a project name is not valid: letters, digits, _ . and - only, no comma")
)
