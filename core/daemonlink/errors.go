package daemonlink

import (
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	errInstanceUnrecorded    = localized.NewSentinel(clitext.HostFaultDaemonInstanceUnrecorded, "the daemon serving this state has recorded no instance id yet, so its sockets cannot be named: it is still starting, try again in a moment")
	errEventsUnreachable     = localized.NewSentinel(clitext.HostFaultDaemonEventsUnreachable, "the daemon does not answer on its events socket")
	errEmptyAnswer           = localized.NewSentinel(clitext.HostFaultCommandSocketEmpty, "command socket: empty response")
	errProtocolMismatch      = localized.NewSentinel(clitext.HostFaultProtocolMismatch, "command socket: daemon speaks another protocol version")
	errEventProtocolMismatch = localized.NewSentinel(clitext.HostFaultEventProtocolMismatch, "events socket: daemon speaks another protocol version")
)

// NotRunningError reports that no daemon listens on Socket, which is empty when no instance id is recorded to name one.
type NotRunningError struct {
	Socket string
}

func (e *NotRunningError) Error() string {
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

// Phrase returns the failure in lang.
func (e *NotRunningError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	if e.Socket == "" {
		return messages.CausedText(lang, nil, clitext.HostFaultDaemonInstanceUnrecorded, nil)
	}
	return messages.For(lang).Text(clitext.CommandSocketAbsent, clitext.Params{clitext.ParamPath: e.Socket})
}

func (e *NotRunningError) Unwrap() error {
	if e.Socket == "" {
		return errInstanceUnrecorded
	}
	return nil
}

// IsNotRunning reports whether err says that no daemon listens.
func IsNotRunning(err error) bool {
	_, ok := errors.AsType[*NotRunningError](err)
	return ok
}

// DialError reports a socket that exists but whose daemon refused or dropped the connection.
type DialError struct {
	Path  string
	Cause error
}

func (e *DialError) Error() string {
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

// Phrase returns the failure and its cause in lang.
func (e *DialError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.CausedText(lang, e.Cause, clitext.CommandSocketDial, clitext.Params{clitext.ParamPath: e.Path})
}

func (e *DialError) Unwrap() error { return e.Cause }

// EventsError reports an events socket that cannot be read, because nothing listens there or because it broke.
type EventsError struct {
	Path  string
	Cause error
}

func (e *EventsError) Error() string {
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

// Phrase returns the failure in lang.
func (e *EventsError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.CausedText(lang, errEventsUnreachable, clitext.DaemonEventsSocket, clitext.Params{clitext.ParamPath: e.Path})
}

func (e *EventsError) Unwrap() []error { return []error{errEventsUnreachable, e.Cause} }

type decodeError struct {
	cause error
}

func (e *decodeError) Error() string {
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

func (e *decodeError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.CausedText(lang, e.cause, clitext.CommandSocketDecode, nil)
}

func (e *decodeError) Unwrap() error { return e.cause }

type commandError struct {
	message string
	output  string
}

func (e *commandError) Error() string { return e.message }

func (e *commandError) PartialOutput() string { return e.output }

type noticedError struct {
	commandError

	notice contracts.Notice
}

func (e *noticedError) Notice() contracts.Notice { return e.notice }
