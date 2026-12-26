package handover

import (
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	// ErrTwoPlaces refuses an order that places the new session both under a category and on a channel.
	ErrTwoPlaces = localized.NewSentinel(clitext.HostFaultHandoffTargets, "--under and --channel-id are exclusive: a category holds a new conversation, a channel adopts an existing one")
	// ErrAgentPlace refuses a session that chooses where the new conversation shows.
	ErrAgentPlace = localized.NewSentinel(clitext.HostFaultHandoffAgentTargets, "an agent hands off only under its own session: --under and --channel-id are the operator's to choose")
	// ErrAgentHost refuses a session that chooses another machine.
	ErrAgentHost = localized.NewSentinel(clitext.HostFaultHandoffAgentHost, "an agent hands off on its own machine: choosing another machine is the operator's call, or the agent moves its own session with session move, which asks the operator")
	// ErrNoSource refuses an order that names no session to hand over.
	ErrNoSource = localized.NewSentinel(clitext.HostFaultHandoffNoSource, "name the session to hand off with --name")
	// ErrBusy refuses a session whose tree is already handing over.
	ErrBusy = localized.NewSentinel(clitext.HostFaultHandoffBusy, "a handoff from this session is already running: wait for it to finish")
	// ErrQuota refuses a session whose tree handed over too often in the last hour.
	ErrQuota = localized.NewSentinel(clitext.HostFaultHandoffQuota, "this session has reached its handoff limit for the last hour: the operator can still run the handoff")
)

// MissingSessionError reports that no session is recorded under Name.
type MissingSessionError struct {
	Name string
}

func (e *MissingSessionError) Error() string {
	return fmt.Sprintf("no session named %q", e.Name)
}

// Notice returns the notice that renders MissingSessionError in the caller's language.
func (e *MissingSessionError) Notice() contracts.Notice {
	return clitext.NamedNotice(contracts.CodeSessionNotFound, e.Name)
}

// BriefError reports that Source wrote no brief, so nothing was opened.
type BriefError struct {
	Source string
	Cause  error
}

func (e *BriefError) Error() string {
	return fmt.Sprintf("the brief from %q: %v", e.Source, e.Cause)
}

func (e *BriefError) Unwrap() error { return e.Cause }

// UndeliveredError reports that Target is open and never received its brief.
type UndeliveredError struct {
	Target string
	Cause  error
}

func (e *UndeliveredError) Error() string {
	return fmt.Sprintf("the brief did not reach session %q: %v", e.Target, e.Cause)
}

func (e *UndeliveredError) Unwrap() error { return e.Cause }

// InheritedAccountError reports that the new session refuses Account, which Order did not choose: it comes from the source.
type InheritedAccountError struct {
	Order   Order
	Account string
	Cause   error
}

func (e *InheritedAccountError) Error() string {
	return fmt.Sprintf("the account %q inherited from session %q is refused: %v", e.Account, e.Order.Source, e.Cause)
}

func (e *InheritedAccountError) Unwrap() error { return e.Cause }
