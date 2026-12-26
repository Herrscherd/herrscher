package live

import (
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

// ErrNoPendingChoice is the cause of a choice that nothing asked for, or that was already made.
var ErrNoPendingChoice = localized.NewSentinel(clitext.HostFaultNoPendingChoice, "has no pending choice")

// NotRunningError reports a session that does not run.
type NotRunningError struct {
	Name string
}

// Error returns the refusal in English, for the log.
func (e *NotRunningError) Error() string {
	return fmt.Sprintf("no live session named %q", e.Name)
}

// Notice returns the notice that tells a person the session was not found.
func (e *NotRunningError) Notice() contracts.Notice {
	return clitext.NamedNotice(contracts.CodeSessionNotFound, e.Name)
}

// ChoiceRefusedError reports a choice that the named session did not take.
type ChoiceRefusedError struct {
	Name string
}

// Error returns the refusal in English, for the log.
func (e *ChoiceRefusedError) Error() string {
	return fmt.Sprintf("session %q did not take this choice", e.Name)
}

// Unwrap returns ErrNoPendingChoice, the only cause of this refusal.
func (e *ChoiceRefusedError) Unwrap() error {
	return ErrNoPendingChoice
}

// Notice returns the notice that tells a person the choice was refused.
func (e *ChoiceRefusedError) Notice() contracts.Notice {
	return clitext.NamedNotice(contracts.CodeChoiceRefused, e.Name)
}

// Phrase returns the refusal in the reader's language.
func (e *ChoiceRefusedError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.Line(lang, clitext.SessionChoiceRefused, clitext.Params{clitext.ParamName: e.Name})
}

// NoTurnError reports a session that has no turn to interrupt.
type NoTurnError struct {
	Name string
}

// Error returns the refusal in English, for the log.
func (e *NoTurnError) Error() string {
	return fmt.Sprintf("session %q has no turn in flight", e.Name)
}

// Phrase returns the refusal in the reader's language.
func (e *NoTurnError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.Line(lang, clitext.SessionNoTurn, clitext.Params{clitext.ParamName: e.Name})
}
