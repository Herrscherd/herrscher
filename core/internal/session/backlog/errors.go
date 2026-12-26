package backlog

import (
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

// What stops an awaited task, or a change to a kept message.
var (
	ErrTimeout       = localized.NewSentinel(clitext.HostFaultSeedTimeout, "seed timeout")
	ErrRefusedBudget = localized.NewSentinel(clitext.HostFaultSeedRefusedBudget, "seed refused: the budget ceiling is reached, the seed did not run")
	ErrAbandoned     = localized.NewSentinel(clitext.HostFaultSeedAbandoned, "seed abandoned: the session stopped before the seed ran")
	ErrNotSaved      = localized.NewSentinel(clitext.HostFaultQueueKeptNotSaved, "the kept turn could not be written to the store, nothing was changed")
)
