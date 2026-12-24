package host

import (
	"errors"
	"fmt"
	"io"
	"log/slog"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

type stateAnnouncer struct {
	messages *clitext.Messages
	lang     i18n.Language
	log      *slog.Logger
	out      io.Writer
}

func (a stateAnnouncer) announce(key clitext.Key, params clitext.Params) {
	text := a.messages.Line(a.lang, key, params)
	a.log.Info("instance id", "key", string(key), "change", text)
	obs.LogWriteFailure(fmt.Fprintln(warningWriter(a.out), text))
}

func localizeStoredInstanceError(messages *clitext.Messages, lang i18n.Language, err error) error {
	text, ok := storedInstanceText(messages, lang, err)
	if !ok {
		return err
	}
	return cli.Phrase(text, err)
}

func approvalPersonText(messages *clitext.Messages, lang i18n.Language, err error) (string, bool) {
	addressed, found := errors.AsType[*approvalPersonError](err)
	if !found {
		return "", false
	}
	return messages.Line(lang, clitext.HostFaultApprovalPerson, clitext.Params{clitext.ParamPerson: addressed.person}), true
}

func storedInstanceText(messages *clitext.Messages, lang i18n.Language, err error) (string, bool) {
	if invalid, ok := errors.AsType[*storedInstanceInvalidError](err); ok {
		return messages.Line(lang, clitext.InstanceStoredInvalid, invalid.params()), true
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
