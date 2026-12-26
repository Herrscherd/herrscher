package settings

import (
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	// ErrMissingChannel is returned when a home is set without naming a channel.
	ErrMissingChannel = localized.NewSentinel(clitext.HostErrMissingChannel, "missing channel")
	// ErrMissingPath is returned when the source checkout is set without a path.
	ErrMissingPath = localized.NewSentinel(clitext.HostErrMissingPath, "missing path")
	// ErrNoChannelAdmin is returned when a home is set while no running gateway manages channels.
	ErrNoChannelAdmin = localized.NewSentinel(clitext.HostErrNoChannelAdmin, "no running gateway manages channels")
)

// HomeKindError reports a channel whose kind, none of Kinds, cannot be a home.
type HomeKindError struct {
	Channel string
	Kind    string
	Kinds   []string
}

func (e *HomeKindError) Error() string {
	return fmt.Sprintf("channel %s is %q: home must be %s", e.Channel, e.Kind, clitext.Choices(e.Kinds).Text(i18n.English))
}

// Notice returns the notice that tells a client which kinds of channel can be a home.
func (e *HomeKindError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeChannelKindHome, Args: []contracts.Arg{contracts.Ref("Channel", e.Channel), contracts.Text("Kind", e.Kind), contracts.List("Kinds", e.Kinds)}}
}

// InspectError reports that the gateway could not say what kind of channel Channel is.
type InspectError struct {
	Channel string
	Cause   error
}

func (e *InspectError) Error() string {
	return fmt.Sprintf("inspect channel %s: %v", e.Channel, e.Cause)
}

func (e *InspectError) Unwrap() error { return e.Cause }

// RecordError reports that a choice of the operator could not be recorded.
type RecordError struct {
	Cause error
}

func (e *RecordError) Error() string {
	return fmt.Sprintf("record the choice of the operator: %v", e.Cause)
}

func (e *RecordError) Unwrap() error { return e.Cause }

// UnsupportedLanguageError reports a locale naming no language the daemon speaks.
type UnsupportedLanguageError struct {
	Asked string
	Cause error
}

func (e *UnsupportedLanguageError) Error() string {
	return fmt.Sprintf("language %q: %v", e.Asked, e.Cause)
}

func (e *UnsupportedLanguageError) Unwrap() error { return e.Cause }
