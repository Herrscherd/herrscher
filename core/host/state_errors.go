package host

import (
	"errors"
	"fmt"
	"io"
	"log/slog"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func renderText(cliMessages *clitext.Messages, lang i18n.Language, key clitext.Key, params clitext.Params) string {
	text, err := cliMessages.Text(i18n.Resolve(lang), key, clitext.Printable(params))
	if err != nil {
		return string(key)
	}
	return text
}

type stateAnnouncer struct {
	cliMessages *clitext.Messages
	lang        i18n.Language
	log         *slog.Logger
	out         io.Writer
}

func (a stateAnnouncer) announce(key clitext.Key, params clitext.Params) {
	text := renderText(a.cliMessages, a.lang, key, params)
	a.log.Info("instance id", "key", string(key), "change", text)
	logWriteFailure(fmt.Fprintln(warningWriter(a.out), text))
}

func localizeStateFormatError(cliMessages *clitext.Messages, lang i18n.Language, err error) error {
	text, ok := stateFormatText(cliMessages, lang, err)
	if !ok {
		return err
	}
	return localizedHostError{text: text, cause: err}
}

func approvalPersonText(cliMessages *clitext.Messages, lang i18n.Language, err error) (string, bool) {
	addressed, found := errors.AsType[*approvalPersonError](err)
	if !found {
		return "", false
	}
	return renderText(cliMessages, lang, clitext.HostFaultApprovalPerson, clitext.Params{clitext.ParamPerson: addressed.person}), true
}

func levelUnheldText(cliMessages *clitext.Messages, lang i18n.Language, err error) (string, bool) {
	unheld, found := errors.AsType[*levelUnheldError](err)
	if !found {
		return "", false
	}
	return renderText(cliMessages, lang, clitext.HostFaultLevelUnheld, clitext.Params{
		clitext.ParamVerb:     unheld.verb,
		clitext.ParamLevel:    unheld.level,
		clitext.ParamResource: unheld.resource,
	}), true
}

func stateFormatText(cliMessages *clitext.Messages, lang i18n.Language, err error) (string, bool) {
	if incompatible, ok := errors.AsType[*state.IncompatibleFormatError](err); ok {
		return renderText(cliMessages, lang, clitext.StateIncompatible, clitext.Params{clitext.ParamPath: incompatible.Path}), true
	}
	if invalid, ok := errors.AsType[*storedInstanceInvalidError](err); ok {
		return renderText(cliMessages, lang, clitext.InstanceStoredInvalid, invalid.params()), true
	}
	return "", false
}

type instanceUnsetError struct {
	path string
}

func (e *instanceUnsetError) Error() string {
	return "state " + e.path + " records no instance id and none is configured: run herrscher serve once"
}

type storedInstanceInvalidError struct {
	path  string
	value string
}

func (e *storedInstanceInvalidError) Error() string {
	return "state " + e.path + " records the invalid instance id " + e.value
}

func (e *storedInstanceInvalidError) params() clitext.Params {
	return clitext.Params{clitext.ParamPath: e.path, clitext.ParamValue: e.value}
}
