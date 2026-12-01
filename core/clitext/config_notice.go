package clitext

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"sync"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/language"
)

var (
	configNoticeMu    sync.Mutex
	configNoticeFiles = make(map[*os.File]bool)
)

// ConfigSwitchText renders in lang the operator notice for a config.json switch that is not true or false, naming the key, the value and the config file; it reports false for any other error.
func ConfigSwitchText(messages *Messages, lang i18n.Language, err error) (string, bool) {
	switchErr, ok := errors.AsType[config.SwitchValueError](err)
	if !ok {
		return "", false
	}
	params := Params{ParamName: switchErr.Key, ParamValue: switchErr.Shown(), ParamPath: config.DefaultPath()}
	return renderNotice(messages, lang, ConfigSwitch, params, switchErr), true
}

// ConfigSwitchValueText renders in lang the notice for a config.json switch that is not true or false, without the config file path, so that it can reach tool output an agent may repeat; it reports false for any other error.
func ConfigSwitchValueText(messages *Messages, lang i18n.Language, err error) (string, bool) {
	switchErr, ok := errors.AsType[config.SwitchValueError](err)
	if !ok {
		return "", false
	}
	params := Params{ParamName: switchErr.Key, ParamValue: switchErr.Shown()}
	return renderNotice(messages, lang, ConfigSwitchValue, params, switchErr), true
}

func renderNotice(messages *Messages, lang i18n.Language, key Key, params Params, fallback error) string {
	text, textErr := messages.Text(lang, key, params)
	if textErr != nil {
		return fallback.Error()
	}
	return text
}

// ReportConfigError writes the operator notice for an invalid config.json switch to writer and ignores any other error. A *os.File receives it once per process; any other writer receives it on every call. A nil writer is ignored.
func ReportConfigError(writer io.Writer, err error) {
	if writer == nil {
		return
	}
	text, ok := ConfigSwitchText(NewMessages(), language.ForClient(""), err)
	if !ok {
		return
	}
	configNoticeMu.Lock()
	defer configNoticeMu.Unlock()
	if file, isFile := writer.(*os.File); isFile {
		if configNoticeFiles[file] {
			return
		}
		configNoticeFiles[file] = true
	}
	if _, writeErr := fmt.Fprintln(writer, text); writeErr != nil {
		slog.Warn("config notice not written", "err", writeErr)
	}
}
