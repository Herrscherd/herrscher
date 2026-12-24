package host

import (
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	errProjectRoleTooLow = localized.NewSentinel(clitext.HostFaultProjectRole, "the person's role in the session's project is too low to move the session")
	errProjectHostDenied = localized.NewSentinel(clitext.HostFaultProjectHost, "the destination is not a host of the session's project")
)
