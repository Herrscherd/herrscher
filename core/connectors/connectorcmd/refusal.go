package connectorcmd

import (
	"strconv"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	errPruneTarget    = localized.NewSentinel(clitext.HostFaultConnectorPruneTarget, "name what to prune: --session <name>, or --gone for every session the daemon no longer holds")
	errMixedForms     = localized.NewSentinel(clitext.HostFaultConnectorMixedForms, "name the instance and the paths once each, either as words or as flags, and nothing more")
	errAgentMissing   = localized.NewSentinel(clitext.HostFaultConnectorAgentMissing, "name an agent, or * for every agent the instance does not name")
	errLocalForbidden = localized.NewSentinel(clitext.HostFaultConnectorLocalForbidden, "only a session or the operator's own terminal reads into or writes from a local file")
	errProposalName   = localized.NewSentinel(clitext.HostFaultConnectorProposalName, "name a proposal (see the proposals verb of its family)")
	errAddParameter   = localized.NewSentinel(clitext.HostFaultConnectorAddParameter, "add takes a name, --kind, --folders, --agents and the settings of the kinds that are not secret; never a secret, which the operator types in a terminal")
)

// ProposeOnlyError refuses a session an operation it can only propose. Reason says so in the language of the caller.
type ProposeOnlyError struct {
	Reason string
}

func (e *ProposeOnlyError) Error() string { return e.Reason }

type limitError struct {
	Family string
	Limit  string
}

func (e *limitError) Error() string {
	return e.Family + " log: --limit takes a positive number, not " + strconv.Quote(e.Limit)
}
