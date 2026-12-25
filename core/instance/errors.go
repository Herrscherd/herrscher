package instance

import (
	"fmt"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

const paramHave = "Have"

// InvalidRequestError reports a setting that asks for an id that is not well formed: Value itself or, when Derived is set, the id built from the owner id Value.
type InvalidRequestError struct {
	Value   string
	Derived string

	source clitext.Key
}

func (e *InvalidRequestError) Error() string {
	if e.Derived != "" {
		return fmt.Sprintf("owner id %q derives the invalid instance id %q", e.Value, e.Derived)
	}
	return fmt.Sprintf("invalid instance id %q", e.Value)
}

// Phrase names the setting to fix in lang.
func (e *InvalidRequestError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	source := messages.For(lang).Text(e.source, nil)
	if e.Derived != "" {
		return messages.Line(lang, clitext.ServeInstanceIDInvalidOwner, clitext.Params{"Value": e.Value, "Derived": e.Derived, clitext.ParamSource: source})
	}
	return messages.Line(lang, clitext.ServeInstanceIDInvalid, clitext.Params{"Value": e.Value, clitext.ParamSource: source})
}

// MismatchError reports settings that ask for Want while the state recorded Have, which never changes once written. InUse says sessions live under Have.
type MismatchError struct {
	Have  string
	Want  string
	InUse bool

	source clitext.Key
	remedy clitext.Key
}

func (e *MismatchError) Error() string {
	return fmt.Sprintf("the state records instance id %q, the settings ask for %q", e.Have, e.Want)
}

// Phrase names the setting that asks for another id, and how to ask for the recorded one, in lang.
func (e *MismatchError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	reader := messages.For(lang)
	source := reader.Text(e.source, nil)
	remedy := reader.Text(e.remedy, clitext.Params{paramHave: e.Have})
	if e.InUse {
		return messages.Line(lang, clitext.ServeInstanceIDMismatch, clitext.Params{paramHave: e.Have, "Want": e.Want, clitext.ParamSource: source, "Remedy": remedy})
	}
	return messages.Line(lang, clitext.ServeInstanceIDMismatchUnused, clitext.Params{paramHave: e.Have, "Want": e.Want, clitext.ParamSource: source, "Remedy": remedy})
}

// InvalidRecordError reports a state whose recorded id is not well formed, so no path may be built from it.
type InvalidRecordError struct {
	Path  string
	Value string
}

func (e *InvalidRecordError) Error() string {
	return "state " + e.Path + " records the invalid instance id " + e.Value
}

// Phrase names the state and the id to put back in lang.
func (e *InvalidRecordError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.Line(lang, clitext.InstanceStoredInvalid, clitext.Params{clitext.ParamPath: e.Path, clitext.ParamValue: e.Value})
}

// UnsetError reports a state that records no id while no setting asks for one: only the daemon that owns the state may invent it.
type UnsetError struct {
	Path string
}

func (e *UnsetError) Error() string {
	return "state " + e.Path + " records no instance id and none is configured: run herrscher serve once"
}

// Phrase says in lang how to give the state its id.
func (e *UnsetError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.Line(lang, clitext.InstanceUnset, clitext.Params{clitext.ParamPath: e.Path})
}

// RecordError reports an id that could not be written into the state.
type RecordError struct {
	Err error
}

func (e *RecordError) Error() string {
	return "persist instance id: " + e.Err.Error()
}

func (e *RecordError) Unwrap() error {
	return e.Err
}

// Phrase says in lang what kept the id from being written.
func (e *RecordError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.CausedText(lang, e.Err, clitext.ServeInstancePersist, nil)
}
