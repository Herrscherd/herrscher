package coordination

import (
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	roleSession = "session"
	roleLead    = "lead"
	roleWorker  = "worker"
	roleParent  = "parent"

	nilErrorText = "<nil>"
)

var (
	errFanoutNoTasks        = localized.NewSentinel(clitext.HostFaultFanoutNoTasks, "fanout: no tasks")
	errRouteEmptyTask       = localized.NewSentinel(clitext.HostFaultRouteEmptyTask, "route: empty task")
	errRouteNoAgent         = localized.NewSentinel(clitext.HostFaultRouteNoAgent, "route: no agent matches task")
	errSealExpectedPositive = localized.NewSentinel(clitext.HostFaultSealExpectedPositive, "seal refused: expected must be > 0")
)

type missingSessionError struct {
	Role string
	Name string
}

func (e *missingSessionError) Error() string {
	return fmt.Sprintf("no %s named %q", e.Role, e.Name)
}

func (e *missingSessionError) Notice() contracts.Notice {
	if e.Role == roleSession {
		return clitext.NamedNotice(contracts.CodeSessionNotFound, e.Name)
	}
	return contracts.Notice{Code: contracts.CodeEntityNotFound, Args: entity(e.Role, e.Name)}
}

type unknownWorkerError struct {
	Name string
}

func (e *unknownWorkerError) Error() string {
	return fmt.Sprintf("unknown worker %q", e.Name)
}

func (e *unknownWorkerError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeEntityUnknown, Args: entity(roleWorker, e.Name)}
}

func entity(kind, name string) []contracts.Arg {
	return []contracts.Arg{contracts.Text("Kind", kind), contracts.Text("Name", name)}
}

// UnknownAgentError reports an agent that nobody created.
type UnknownAgentError struct {
	Name string
}

func (e *UnknownAgentError) Error() string {
	return fmt.Sprintf("unknown agent %q", e.Name)
}

// Notice returns the notice that renders UnknownAgentError in the caller's language.
func (e *UnknownAgentError) Notice() contracts.Notice {
	return clitext.NamedNotice(contracts.CodeUnknownAgent, e.Name)
}

type uncommittedError struct {
	Role string
	Name string
}

func (e *uncommittedError) Error() string {
	return fmt.Sprintf("%s %q has uncommitted changes; commit first", e.Role, e.Name)
}

type noIsolatedWorktreeError struct {
	Session string
}

func (e *noIsolatedWorktreeError) Error() string {
	return fmt.Sprintf("session %q has no isolated worktree to continue", e.Session)
}

type freeNameExhaustedError struct {
	Base  string
	Tries int
}

func (e *freeNameExhaustedError) Error() string {
	return fmt.Sprintf("no free session name for %q after %d tries", e.Base, e.Tries)
}

type seedTimedOutError struct {
	Session string
}

func (e *seedTimedOutError) Error() string {
	if e == nil {
		return nilErrorText
	}
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

func (e *seedTimedOutError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.Line(lang, clitext.CoordinationSeedTimedOut, clitext.Params{clitext.ParamName: e.Session})
}

// OrphanedSessionError reports a worker that did not start and that could not be closed either.
type OrphanedSessionError struct {
	Session  string
	seed     error
	rollback error
}

func (e *OrphanedSessionError) Error() string {
	if e == nil {
		return nilErrorText
	}
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

// Unwrap returns what kept the worker from starting and what kept it from being closed.
func (e *OrphanedSessionError) Unwrap() []error {
	if e == nil {
		return nil
	}
	return []error{e.seed, e.rollback}
}

// Phrase says the error in the language given.
func (e *OrphanedSessionError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.CausedText(lang, e.rollback, clitext.CoordinationOrphaned, clitext.Params{clitext.ParamName: e.Session})
}

// OrphanReportError refuses the report of a worker that did not start and was left behind.
type OrphanReportError struct {
	Session string
}

func (e *OrphanReportError) Error() string {
	if e == nil {
		return nilErrorText
	}
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

// Phrase says the error in the language given.
func (e *OrphanReportError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.Line(lang, clitext.CoordinationOrphanReportRefused, clitext.Params{clitext.ParamName: e.Session})
}

type noParentError struct {
	Session string
}

func (e *noParentError) Error() string {
	return fmt.Sprintf("session %q has no parent; nothing to deliver", e.Session)
}

type deliveryTimeoutError struct {
	Role string
	Name string
}

func (e *deliveryTimeoutError) Error() string {
	return fmt.Sprintf("delivery to %s %q timed out", e.Role, e.Name)
}

type notAWorkerError struct {
	Worker string
	Lead   string
}

func (e *notAWorkerError) Error() string {
	return fmt.Sprintf("%q is not a worker of %q", e.Worker, e.Lead)
}

type sealBelowCohortError struct {
	Expected int
	Cohort   int
}

func (e *sealBelowCohortError) Error() string {
	return fmt.Sprintf("expected %d below current cohort size %d", e.Expected, e.Cohort)
}
