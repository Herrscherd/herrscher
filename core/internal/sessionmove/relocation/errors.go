package relocation

import (
	"errors"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	// ErrSameHost refuses to move a session to the host it already runs on.
	ErrSameHost = localized.NewSentinel(clitext.HostFaultMoveSameHost, "the session already runs on that host: name another host to move it")
	// ErrBusy refuses to move a session that did not rest between two turns.
	ErrBusy = localized.NewSentinel(clitext.HostFaultMoveBusy, "the session is in a turn or has messages waiting: move it between two turns")
	// ErrFailed is wrapped by StoppedError.
	ErrFailed = localized.NewSentinel(clitext.HostFaultMoveFailed, "the session move stopped and the session stays on its origin host")
	// ErrScratch refuses to move a session that has no worktree.
	ErrScratch = localized.NewSentinel(clitext.HostFaultMoveScratch, "a scratch session has no worktree to move")
	// ErrRunDir refuses to move a session whose agent does not run at the root of its worktree.
	ErrRunDir = localized.NewSentinel(clitext.HostFaultMoveRunDir, "the session runs in a subdirectory of its worktree: that layout cannot move yet")
	// ErrNotGit is what CreateAt answers when the destination could make no worktree.
	ErrNotGit = localized.NewSentinel(clitext.HostFaultMoveNotGit, "the destination project is not a git repository: nothing to carry the session into")
	// ErrHandOverRefused stops a move whose conversation the agent of the destination did not take.
	ErrHandOverRefused = localized.NewSentinel(clitext.HostFaultMoveHandoffRefused, "the destination did not take the conversation handoff")
	// ErrStopping refuses to postpone a move while the daemon stops.
	ErrStopping = localized.NewSentinel(clitext.HostFaultMoveStopping, "the daemon is stopping: ask for the move again once it is back")
	// ErrPending refuses to postpone a second move of a session.
	ErrPending = localized.NewSentinel(clitext.HostFaultMovePending, "a move of this session already waits for the end of its turn: wait for it to run before asking again")
)

// StoppedError reports the step at which a move stopped. The session stays on its origin.
type StoppedError struct {
	Stage *sessionmove.StageError
}

func stopped(err error) error {
	stage, found := errors.AsType[*sessionmove.StageError](err)
	if !found {
		return err
	}
	return &StoppedError{Stage: stage}
}

// Error returns the failure in English.
func (e *StoppedError) Error() string {
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

// Phrase returns the failure in lang, with the copy left on the destination when there is one.
func (e *StoppedError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	text := messages.CausedText(lang, e.Stage.Err, clitext.HostFaultMoveStopped, clitext.Params{
		clitext.ParamStage: stageText(messages, lang, e.Stage.Stage),
	})
	if e.Stage.Partial() {
		text += " " + messages.CausedText(lang, e.Stage.Cleanup, clitext.HostFaultMovePartial, nil)
	}
	return text
}

// Unwrap returns ErrFailed and the step that stopped.
func (e *StoppedError) Unwrap() []error {
	return []error{ErrFailed, e.Stage}
}

func stageText(messages *clitext.Messages, lang i18n.Language, stage sessionmove.Stage) string {
	key, known := stageKey(stage)
	if !known {
		return string(stage)
	}
	return messages.For(lang).Text(key, nil)
}

func stageKey(stage sessionmove.Stage) (clitext.Key, bool) {
	switch stage {
	case sessionmove.StageTranscript:
		return clitext.HostFaultMoveStageTranscript, true
	case sessionmove.StagePrepare:
		return clitext.HostFaultMoveStagePrepare, true
	case sessionmove.StageCapture:
		return clitext.HostFaultMoveStageCapture, true
	case sessionmove.StageReceive:
		return clitext.HostFaultMoveStageReceive, true
	case sessionmove.StageApply:
		return clitext.HostFaultMoveStageApply, true
	case sessionmove.StageDeposit:
		return clitext.HostFaultMoveStageDeposit, true
	case sessionmove.StageCommit:
		return clitext.HostFaultMoveStageCommit, true
	}
	return "", false
}

// LeftAtDestinationError reports a session that did not start on its destination and could not be recorded back on its
// origin: it stays recorded on the destination.
type LeftAtDestinationError struct {
	Cause error
}

// Error returns the failure in English.
func (e *LeftAtDestinationError) Error() string {
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

// Phrase returns the failure in lang.
func (e *LeftAtDestinationError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.CausedText(lang, e.Cause, clitext.HostFaultMoveStateAtDest, nil)
}

// Unwrap returns sessionmove.ErrStateAtDestination, which keeps the destination as it is, and the cause.
func (e *LeftAtDestinationError) Unwrap() []error {
	return []error{sessionmove.ErrStateAtDestination, e.Cause}
}

// OtherPathError reports a worktree the destination created elsewhere than where the move expects it.
type OtherPathError struct {
	Path string
	Want string
}

// Error returns the failure in English.
func (e *OtherPathError) Error() string {
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

// Phrase returns the failure in lang.
func (e *OtherPathError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.For(lang).Text(clitext.HostFaultMoveDestinationDir, clitext.Params{
		clitext.ParamPath: e.Path,
		clitext.ParamWant: e.Want,
	})
}
