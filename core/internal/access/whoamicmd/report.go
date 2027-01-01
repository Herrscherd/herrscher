package whoamicmd

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/forgeport"
	"github.com/Herrscherd/herrscher/core/identity"
	"github.com/Herrscherd/herrscher/core/internal/access"
)

const (
	setCommand  = `git config --global user.name "Your Name" && git config --global user.email you@example.com`
	unsetValue  = "-"
	labelColumn = 7
)

type daemonView struct {
	identity.Identity

	Person        string   `json:"person,omitempty"`
	PersonName    string   `json:"personName,omitempty"`
	Role          string   `json:"role"`
	Organisations []string `json:"organisations"`
}

func gitReport(messages *clitext.Messages, lang i18n.Language, who identity.Identity) string {
	text := messages.For(lang)
	if who.Empty() {
		return text.Text(clitext.WhoamiEmpty, nil) + "\n" +
			text.Text(clitext.WhoamiSetHint, clitext.Params{clitext.ParamCommand: setCommand})
	}
	rows := []struct{ label, value, key string }{
		{"name", who.Name, "user.name"},
		{"email", who.Email, "user.email"},
		{forgeport.Family(), who.Handle, forgeport.IdentityKey()},
	}
	labelWidth, valueWidth := labelColumn, utf8.RuneCountInString(unsetValue)
	for _, row := range rows {
		labelWidth = max(labelWidth, utf8.RuneCountInString(row.label))
		valueWidth = max(valueWidth, utf8.RuneCountInString(row.value))
	}
	lines := make([]string, 0, len(rows))
	for _, row := range rows {
		value, note := row.value, ""
		if value == "" {
			value, note = unsetValue, text.Text(clitext.WhoamiUnset, nil)
		}
		source := text.Text(clitext.WhoamiRow, clitext.Params{clitext.ParamKey: row.key, clitext.ParamNote: note})
		lines = append(lines, fmt.Sprintf("%-*s %-*s %s", labelWidth, row.label, valueWidth, value, source))
	}
	return strings.Join(lines, "\n")
}

func daemonReport(messages *clitext.Messages, lang i18n.Language, who identity.Identity, known access.Identity) string {
	text := messages.For(lang)
	lines := []string{gitReport(messages, lang, who)}
	if known.Person != "" {
		lines = append(lines, text.Text(clitext.WhoamiPerson, clitext.Params{clitext.ParamID: known.Person, clitext.ParamName: known.Name}))
	}
	lines = append(lines, text.Text(clitext.WhoamiRole, clitext.Params{clitext.ParamRole: known.Role}))
	if len(known.Organisations) == 0 {
		return strings.Join(append(lines, text.Text(clitext.WhoamiOrgs, nil)), "\n")
	}
	return strings.Join(append(lines, text.Text(clitext.WhoamiOrgList, clitext.Params{clitext.ParamNames: clitext.Enumeration(known.Organisations)})), "\n")
}
