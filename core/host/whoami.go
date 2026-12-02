package host

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/identity"
)

// WhoamiOut answers what `herrscher whoami` prints: the identity git describes
// for the current directory, as a report or as JSON. It is exported because the
// verb is not only a daemon verb; main dispatches it locally too, so that the
// one command an operator runs when they suspect a wrong identity works whether
// or not a daemon is up. Reading git needs no daemon; requiring one would put
// the diagnostic behind the thing it is used to diagnose.
func WhoamiOut(ctx context.Context, messages *clitext.Messages, lang i18n.Language, asJSON bool) (string, error) {
	cwd, cwdErr := os.Getwd()
	logCleanup(cwdErr)
	who := identity.FromDir(ctx, cwd)
	if asJSON {
		b, err := json.Marshal(who)
		return string(b), err
	}
	return whoamiReport(messages, lang, who), nil
}

const whoamiSetCommand = `git config --global user.name "Your Name" && git config --global user.email you@example.com`

func whoamiReport(messages *clitext.Messages, lang i18n.Language, who identity.Identity) string {
	if who.Empty() {
		return textOrError(messages.Text(lang, clitext.WhoamiEmpty, nil)) + "\n" +
			textOrError(messages.Text(lang, clitext.WhoamiSetHint, clitext.Params{clitext.ParamCommand: whoamiSetCommand}))
	}
	rows := []struct{ label, value, key string }{
		{paramName, who.Name, "user.name"},
		{"email", who.Email, "user.email"},
		{"github", who.GitHub, "github.user"},
	}
	const unset = "-"
	width := utf8.RuneCountInString(unset)
	for _, r := range rows {
		if n := utf8.RuneCountInString(r.value); n > width {
			width = n
		}
	}
	var builder strings.Builder
	for _, row := range rows {
		value, note := row.value, ""
		if value == "" {
			value, note = unset, textOrError(messages.Text(lang, clitext.WhoamiUnset, nil))
		}
		detail := textOrError(messages.Text(lang, clitext.WhoamiRow, clitext.Params{clitext.ParamKey: row.key, clitext.ParamNote: note}))
		fmt.Fprintf(&builder, "%-7s %-*s %s\n", row.label, width, value, detail)
	}
	return strings.TrimRight(builder.String(), "\n")
}
