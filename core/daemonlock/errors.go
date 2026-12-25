package daemonlock

import (
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
)

// HeldError reports that another daemon serves the state file. PID is 0 when that daemon did not say who it is.
type HeldError struct {
	StatePath string
	PID       int
}

func (e *HeldError) Error() string {
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

// Phrase returns the refusal in lang.
func (e *HeldError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	if e.PID == 0 {
		return messages.For(lang).Text(clitext.LockHeld, clitext.Params{clitext.ParamPath: e.StatePath})
	}
	return messages.For(lang).Text(clitext.LockHeldBy, clitext.Params{clitext.ParamPath: e.StatePath, clitext.ParamPID: e.PID})
}

// InstanceHeldError reports that another daemon serves the instance. Lock names the file or the mutex it holds.
type InstanceHeldError struct {
	Lock string
}

func (e *InstanceHeldError) Error() string {
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

// Phrase returns the refusal in lang.
func (e *InstanceHeldError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.For(lang).Text(clitext.LockInstanceHeld, clitext.Params{clitext.ParamPath: e.Lock})
}

// UnusableError reports a lock that could be neither taken nor found held.
type UnusableError struct {
	Lock  string
	Cause error
}

func (e *UnusableError) Error() string {
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

func (e *UnusableError) Unwrap() error { return e.Cause }

// Phrase returns the failure in lang, followed by its cause.
func (e *UnusableError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.CausedText(lang, e.Cause, clitext.LockUnsafe, clitext.Params{clitext.ParamPath: e.Lock})
}
