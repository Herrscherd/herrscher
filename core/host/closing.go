package host

import (
	"fmt"
	"io"

	"github.com/Herrscherd/herrscher/core/clitext"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/warnsink"
)

func warnTo(messages *clitext.Messages, w io.Writer, lang i18n.Language, key clitext.Key, params map[string]any) {
	obs.LogWriteFailure(fmt.Fprintln(warnsink.Writer(w), messages.For(lang).Text(key, params)))
}

func warnToCaused(messages *clitext.Messages, w io.Writer, lang i18n.Language, cause error, key clitext.Key, params map[string]any) {
	obs.LogWriteFailure(fmt.Fprintln(warnsink.Writer(w), messages.CausedText(lang, cause, key, params)))
}

func warnLive(messages *clitext.Messages, w io.Writer, lang languageSource, key clitext.Key, params map[string]any) {
	warnTo(messages, w, lang(), key, params)
}

func warnLiveCaused(messages *clitext.Messages, w io.Writer, lang languageSource, cause error, key clitext.Key, params map[string]any) {
	warnToCaused(messages, w, lang(), cause, key, params)
}
