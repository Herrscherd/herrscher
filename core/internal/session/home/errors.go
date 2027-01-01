package home

import (
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	// ErrConflictingChannel is returned when a session is asked both to adopt a conversation and to open one under a home.
	ErrConflictingChannel = localized.NewSentinel(clitext.HostErrConflictingChannel, "pass either channel-id or under, not both: one adopts a conversation that exists, the other creates one")
	// ErrConflictingPlacement is returned when a session is asked both to stay in the terminal and to open under a home.
	ErrConflictingPlacement = localized.NewSentinel(clitext.HostErrConflictingPlacement, "terminal-only and under contradict each other: one keeps the session in the terminal, the other puts it in a gateway container")
	// ErrNoChannelAdmin is returned when a conversation is needed while no running gateway manages channels.
	ErrNoChannelAdmin = localized.NewSentinel(clitext.HostErrNoChannelAdmin, "no running gateway manages channels")
	// ErrSalonNotText is returned when a gateway salon is a category or a forum, which cannot hold a conversation.
	ErrSalonNotText = localized.NewSentinel(clitext.HostErrSalonNotText, "this channel cannot receive messages, pick a text channel")
)

// ChannelKindError reports a channel whose kind cannot hold the conversations of the sessions.
type ChannelKindError struct {
	Channel string
	Kind    string
}

func (e *ChannelKindError) Error() string {
	return fmt.Sprintf("channel %s is %q: under must be %s (to run in an existing conversation, pass channel-id)", e.Channel, e.Kind, clitext.Choices(KindsAnOperatorMaySet()).Text(i18n.English))
}

// Notice returns the notice that renders ChannelKindError in the caller's language.
func (e *ChannelKindError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeChannelKindUnder, Args: []contracts.Arg{contracts.Ref("Channel", e.Channel), contracts.Text("Kind", e.Kind), contracts.List("Kinds", KindsAnOperatorMaySet())}}
}

// UnsupportedTypeError reports a home whose type no session can open a conversation in.
type UnsupportedTypeError struct {
	Type string
}

func (e *UnsupportedTypeError) Error() string {
	return fmt.Sprintf("home type %q unsupported", e.Type)
}

// Notice returns the notice that renders UnsupportedTypeError in the caller's language.
func (e *UnsupportedTypeError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeUnsupportedHomeType, Args: []contracts.Arg{contracts.Text("Type", e.Type)}}
}

type gatewayError struct {
	cause error
	key   clitext.Key
}

func (e *gatewayError) Error() string {
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

func (e *gatewayError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.CausedText(lang, e.cause, e.key, nil)
}

func (e *gatewayError) Unwrap() error {
	return e.cause
}

// GatewayCutError reports a conversation asked on a gateway that is switched off.
type GatewayCutError struct {
	Gateway string
}

func (e *GatewayCutError) Error() string {
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

// Phrase says in lang which gateway is switched off.
func (e *GatewayCutError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.For(lang).Text(clitext.HostErrGatewayCut, clitext.Params{clitext.ParamGateway: e.Gateway})
}
