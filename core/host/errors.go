package host

import (
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

// ErrStateLockBusy reports a command that writes the state under its lock while another process holds that lock and no daemon answered.
var ErrStateLockBusy = localized.NewSentinel(clitext.HostFaultStateLockBusy, "the state lock is held by another process (a daemon starting, or another herrscher command) and no daemon answered on the command socket: retry in a moment")

var (
	errDaemonRequired      = localized.NewSentinel(clitext.HostFaultDaemonRequired, "this command needs the running herrscher daemon, and none answered on the command socket")
	errSeedArchivedSession = localized.NewSentinel(clitext.HostFaultSeedArchivedSession, "seed refused: the session is archived")
)
