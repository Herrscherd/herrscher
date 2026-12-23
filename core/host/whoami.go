package host

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"unicode/utf8"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/forgeport"
	"github.com/Herrscherd/herrscher/core/identity"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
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
	who := identity.FromDir(ctx, cwd, forgeport.IdentityKey())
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
		{forgeport.Family(), who.Handle, forgeport.IdentityKey()},
	}
	const unset = "-"
	const labelColumn = 7
	labelWidth := labelColumn
	width := utf8.RuneCountInString(unset)
	for _, row := range rows {
		labelWidth = max(labelWidth, utf8.RuneCountInString(row.label))
		width = max(width, utf8.RuneCountInString(row.value))
	}
	var builder strings.Builder
	for _, row := range rows {
		value, note := row.value, ""
		if value == "" {
			value, note = unset, textOrError(messages.Text(lang, clitext.WhoamiUnset, nil))
		}
		detail := textOrError(messages.Text(lang, clitext.WhoamiRow, clitext.Params{clitext.ParamKey: row.key, clitext.ParamNote: note}))
		fmt.Fprintf(&builder, "%-*s %-*s %s\n", labelWidth, row.label, width, value, detail)
	}
	return strings.TrimRight(builder.String(), "\n")
}

func whoamiDaemonOut(ctx context.Context, messages *clitext.Messages, lang i18n.Language, asJSON bool, store *state.State) (string, error) {
	cwd, cwdErr := os.Getwd()
	logCleanup(cwdErr)
	who := identity.FromDir(ctx, cwd, forgeport.IdentityKey())
	principal := principalOf(ctx)
	holder, err := heldBy(principal, store)
	if err != nil {
		return "", err
	}
	person, name := whoamiPersonOf(store, principal)
	orgs := whoamiOrgsOf(store, person)
	if asJSON {
		body, err := json.Marshal(struct {
			identity.Identity

			Person        string   `json:"person,omitempty"`
			PersonName    string   `json:"personName,omitempty"`
			Role          string   `json:"role"`
			Organisations []string `json:"organisations"`
		}{Identity: who, Person: person, PersonName: name, Role: holder.String(), Organisations: orgs})
		return string(body), err
	}
	var builder strings.Builder
	builder.WriteString(whoamiReport(messages, lang, who))
	if person != "" {
		builder.WriteString("\n" + textOrError(messages.Text(lang, clitext.WhoamiPerson, clitext.Params{clitext.ParamID: person, clitext.ParamName: name})))
	}
	builder.WriteString("\n" + textOrError(messages.Text(lang, clitext.WhoamiRole, clitext.Params{clitext.ParamRole: holder.String()})))
	if len(orgs) == 0 {
		builder.WriteString("\n" + textOrError(messages.Text(lang, clitext.WhoamiOrgs, nil)))
	} else {
		builder.WriteString("\n" + textOrError(messages.Text(lang, clitext.WhoamiOrgList, clitext.Params{clitext.ParamNames: clitext.Enumeration(orgs)})))
	}
	return builder.String(), nil
}

func whoamiOrgsOf(store *state.State, person string) []string {
	if store == nil || person == "" {
		return []string{}
	}
	orgs := store.OrgsOf(person)
	if orgs == nil {
		return []string{}
	}
	return orgs
}

func whoamiPersonOf(store *state.State, principal authz.Principal) (string, string) {
	if store == nil {
		return "", ""
	}
	personID := personOf(store, principal)
	if principal.ID == authz.LocalPrincipal {
		personID, _ = store.PersonOf(authz.LocalPrincipal)
	}
	if personID == "" {
		return "", ""
	}
	found, _ := store.FindPerson(personID)
	return personID, found.Name
}

const whoamiName = "whoami"

// ParseWhoami analyses the whoami arguments against the declaration of the whoami command, without any daemon state.
func ParseWhoami(messages *clitext.Messages, args []string) (contracts.Input, error) {
	node, err := whoamiNode(nil, nil, nil)
	if err != nil {
		return contracts.Input{}, err
	}
	_, input, err := cli.ParseNode(messages, node, append([]string{whoamiName}, args...))
	return input, err
}

func whoamiNode(cliMessages *clitext.Messages, lang languageSource, store *state.State) (contracts.LeafNode, error) {
	name, err := contracts.ParseName(whoamiName)
	if err != nil {
		return contracts.LeafNode{}, err
	}
	return contracts.Leaf(name, contracts.EffectRead, func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
		return cli.Data(whoamiDaemonOut(ctx, cliMessages, lang(), in.JSON, store))
	}).Role(contracts.RoleViewer).Sessions(contracts.SessionReads), nil
}
