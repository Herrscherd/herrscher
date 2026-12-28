package connectors

import (
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	// ErrNoWorktree reports a session that has no worktree to read from or write to.
	ErrNoWorktree = localized.NewSentinel(clitext.HostFaultConnectorNoWorktree, "the session has no worktree to hold the file")
	// ErrLocalPathOutside reports a session path that leaves its worktree, or an operator path that is not absolute.
	ErrLocalPathOutside = localized.NewSentinel(clitext.HostFaultConnectorLocalOutside, "the path leaves the worktree of the session, or the operator gave a path that is not absolute")
	// ErrNoIncarnation reports a session the daemon holds no identity for, which never reaches an instance since its journal could be read by a later session of the same name.
	ErrNoIncarnation = localized.NewSentinel(clitext.HostFaultNoIncarnation, "this session has no persisted identity in the daemon's state, so it reaches no connector")
	// ErrNoDirectory reports a prune of the sessions gone from a service that does not know the daemon's sessions.
	ErrNoDirectory = localized.NewSentinel(clitext.HostFaultConnectorNoDirectory, "only the daemon, which knows its sessions, prunes the journal of the sessions gone")
	// ErrNotRegularFile reports a local source that is not a regular file.
	ErrNotRegularFile = localized.NewSentinel(clitext.HostFaultConnectorNotRegularFile, "the source is not a regular file")
	// ErrPathRequired reports an operation that needs a path and got the root of the instance.
	ErrPathRequired = localized.NewSentinel(clitext.HostFaultConnectorPathRequired, "name a path inside the instance")
	// ErrOperatorOnly reports an admin operation a session asked for: only the operator runs it.
	ErrOperatorOnly = localized.NewSentinel(clitext.HostFaultOperatorOnly, "only the operator runs this operation, never a session, not even with the operator's approval")
	// ErrOperatorOnlyParam reports a parameter kept for the operator that a session gave.
	ErrOperatorOnlyParam = localized.NewSentinel(clitext.HostFaultOperatorOnlyParam, "only the operator gives this parameter, never a session")
	// ErrUnknownEffect reports an operation whose effect the host has no access level for, so no grant can reach it.
	ErrUnknownEffect = localized.NewSentinel(clitext.HostFaultUnknownEffect, "the connector declares an effect the host does not know, so no grant reaches it")
	// ErrUndeclaredSecret reports a sign in that returned a secret its kind does not store.
	ErrUndeclaredSecret = localized.NewSentinel(clitext.HostFaultConnectorUndeclaredSecret, "the sign in returned a secret its kind does not declare")
)

// NotTextError reports a stream returned inline that is not UTF-8 text. Sink
// names the parameter that copies it to a file, empty when the operation has
// none.
type NotTextError struct {
	Sink string
}

func (e *NotTextError) Error() string {
	if e.Sink == "" {
		return "the answer is not UTF-8 text"
	}
	return "the file is not UTF-8 text: copy it to a file with --" + e.Sink
}

// AccessDeniedError reports an agent whose access to an instance does not cover the operation.
type AccessDeniedError struct {
	Family   string
	Instance string
	Agent    string
	Need     Access
	Held     Access
}

func (e *AccessDeniedError) Error() string {
	agent := e.Agent
	if agent == "" {
		agent = "a session with no agent"
	}
	return fmt.Sprintf("%s %q: %s holds %s access and this needs %s. Only the operator grants it, with `herrscher %s grant %s --agent <name> --access %s`.", e.Family, e.Instance, agent, e.Held, e.Need, e.Family, e.Instance, e.Need)
}

// JournalError reports an operation whose journal entry could not be
// written. A read withholds what it found, a copy removes what it staged, and
// a write, which already reached the service, says so.
type JournalError struct {
	Changes bool
	Cause   error
}

var (
	errJournalUnwritten  = localized.NewSentinel(clitext.HostFaultJournalUnwritten, "the journal could not record this operation, so its result is withheld")
	errJournalAfterWrite = localized.NewSentinel(clitext.HostFaultJournalAfterWrite, "the write reached the service, but its journal entry could not be written")
)

func (e *JournalError) sentinel() localized.SentinelError {
	if e.Changes {
		return errJournalAfterWrite
	}
	return errJournalUnwritten
}

// Key returns the catalog key of the sentinel that names the failure.
func (e *JournalError) Key() localized.Key {
	return e.sentinel().Key()
}

func (e *JournalError) Error() string {
	return e.sentinel().Error() + clitext.CauseDetail(i18n.English, e.Cause)
}

func (e *JournalError) Unwrap() []error { return []error{e.sentinel(), e.Cause} }

type unsentError struct {
	cause error
}

func (e *unsentError) Error() string { return e.cause.Error() }

func (e *unsentError) Unwrap() []error { return []error{e.cause, contracts.ErrConnectorUnsent} }
