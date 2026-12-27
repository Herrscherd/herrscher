package projects

import (
	"errors"
	"fmt"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	// ErrSessionRole reports a caller whose role in the project of a session is too low to act on it.
	ErrSessionRole = localized.NewSentinel(clitext.HostFaultProjectRole, "the person's role in the session's project is too low to move the session")
	// ErrSessionHost reports a host the project of a session does not hold.
	ErrSessionHost = localized.NewSentinel(clitext.HostFaultProjectHost, "the destination is not a host of the session's project")
)

// RoleFault gives a refusal of err for the role of the caller the words of a session.
func RoleFault(err error) error {
	if errors.Is(err, ErrRole) || errors.Is(err, ErrNotMember) {
		return fmt.Errorf("%w: %w", ErrSessionRole, err)
	}
	return err
}

// HostFault gives a refusal of err for its host the words of a session.
func HostFault(err error) error {
	if errors.Is(err, ErrHostUnknown) {
		return fmt.Errorf("%w: %w", ErrSessionHost, err)
	}
	return err
}
