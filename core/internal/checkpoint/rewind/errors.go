package rewind

import (
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

// ErrTurnInFlight is wrapped by the refusal to touch a session that has a turn in progress.
const ErrTurnInFlight localized.CauseError = "the session has a turn in progress"

var (
	// ErrConversationRestore refuses a rewind to a checkpoint that holds no conversation position.
	ErrConversationRestore = localized.NewSentinel(clitext.HostFaultConversationRestore, "conversation restore is not available at this checkpoint: "+
		"its backend keeps no message position to return to; nothing was changed")
	// ErrConversationFork refuses a fork from a checkpoint that holds no conversation position.
	ErrConversationFork = localized.NewSentinel(clitext.HostFaultConversationFork, "fork refused: the conversation cannot be taken to this checkpoint "+
		"(its backend keeps no message position); nothing was created")
	// ErrScopeUnknown is what ParseScope answers to a word that names no scope.
	ErrScopeUnknown = localized.NewSentinel(clitext.HostFaultWhatUnknown, "--what takes an unknown value")
	// ErrRewindNeedsDaemon refuses to rewind a conversation outside the running daemon.
	ErrRewindNeedsDaemon = localized.NewSentinel(clitext.HostFaultRewindNeedsDaemon, "session rewind is only available from the running daemon")
	// ErrForkNeedsDaemon refuses a fork outside the running daemon.
	ErrForkNeedsDaemon = localized.NewSentinel(clitext.HostFaultForkNeedsDaemon, "session fork is only available from the running daemon")
	// ErrNotCheckpointable is wrapped by NotCheckpointableError.
	ErrNotCheckpointable = localized.NewSentinel(clitext.HostFaultNotCheckpointable, "has no checkpoints: it runs in no worktree of its own, is a scratch session, or runs on another host")
	// ErrForkNoWorktree is wrapped by the failure of a fork that was created without a worktree.
	ErrForkNoWorktree = localized.NewSentinel(clitext.HostFaultForkNoWorktree, "the new session has no worktree")
)

// NotCheckpointableError refuses the checkpoints of a session that has no worktree of its own on this machine.
type NotCheckpointableError struct {
	Name string
}

// Error returns the refusal in English.
func (e *NotCheckpointableError) Error() string {
	return fmt.Sprintf("session %q %s", e.Name, ErrNotCheckpointable.Error())
}

// Unwrap returns ErrNotCheckpointable.
func (e *NotCheckpointableError) Unwrap() error {
	return ErrNotCheckpointable
}

// Notice returns the notice of the refusal, which names the session.
func (e *NotCheckpointableError) Notice() contracts.Notice {
	return clitext.NamedNotice(contracts.CodeSessionNotCheckpointable, e.Name)
}

// Phrase returns the refusal in lang.
func (e *NotCheckpointableError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.For(lang).Text(clitext.SessionNotCheckpointable, clitext.Params{clitext.ParamName: e.Name})
}
