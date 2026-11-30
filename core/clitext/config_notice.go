package clitext

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/language"
)

var (
	configNoticeMu      sync.Mutex
	configNoticeWriters = make(map[io.Writer]bool)
)

// ConfigContextDeltaText renders in lang the notice for a config.json contextDelta.enabled that is not true or false, and reports false for any other error.
func ConfigContextDeltaText(messages *Messages, lang i18n.Language, err error) (string, bool) {
	switchErr, ok := errors.AsType[config.ContextDeltaValueError](err)
	if !ok {
		return "", false
	}
	text, textErr := messages.Text(lang, ConfigContextDelta, Params{
		ParamName:  "contextDelta.enabled",
		ParamValue: switchErr.Raw,
		ParamPath:  config.DefaultPath(),
	})
	if textErr != nil {
		return switchErr.Error(), true
	}
	return text, true
}

// ReportConfigError writes the notice for an invalid contextDelta.enabled to w, once per writer, and ignores any other error.
func ReportConfigError(writer io.Writer, err error) {
	text, ok := ConfigContextDeltaText(NewMessages(), language.ForClient(""), err)
	if !ok {
		return
	}
	configNoticeMu.Lock()
	defer configNoticeMu.Unlock()
	if configNoticeWriters[writer] {
		return
	}
	configNoticeWriters[writer] = true
	if _, writeErr := fmt.Fprintln(writer, text); writeErr != nil {
		slog.Warn("config notice not written", "err", writeErr)
	}
}
