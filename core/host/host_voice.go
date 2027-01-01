package host

import (
	"io"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/errortext"
)

type hostVoice struct {
	messages  *clitext.Messages
	languages spokenLanguages
	warnings  io.Writer
}

func (v hostVoice) lostWarningLine(lost int) string {
	return v.messages.For(v.languages.operator()).Text(clitext.WarnWarningsDropped, map[string]any{clitext.ParamCount: lost})
}

func (v hostVoice) writeStillRunningLine() string {
	return v.messages.For(v.languages.operator()).Text(clitext.WarnWriteStillRunning, nil)
}

func (v hostVoice) localized(err error) error {
	return errortext.Localize(v.messages, v.languages.operator(), err)
}
