package scheduler

import (
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

// BusyError reports a schedule whose previous turn is still being handed over.
type BusyError struct {
	Name string
}

func (e *BusyError) Error() string {
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

// Phrase returns the sentence of the refusal in lang.
func (e *BusyError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.For(lang).Text(clitext.HostScheduleBusy, clitext.Params{clitext.ParamName: e.Name})
}

// NotTakenError reports a fired schedule whose task reached no session.
type NotTakenError struct {
	Name string
}

func (e *NotTakenError) Error() string {
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

// Phrase returns the sentence of the failure in lang.
func (e *NotTakenError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.For(lang).Text(clitext.HostScheduleNotTaken, clitext.Params{clitext.ParamName: e.Name})
}

// NoDaemonError reports a schedule fired by hand where no daemon runs to open or reach its session.
type NoDaemonError struct {
	Name string
}

func (e *NoDaemonError) Error() string {
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

// Phrase returns the sentence of the refusal in lang.
func (e *NoDaemonError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.For(lang).Text(clitext.HostScheduleNoDaemon, clitext.Params{clitext.ParamName: e.Name})
}
