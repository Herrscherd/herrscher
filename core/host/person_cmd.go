package host

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	errPersonIDMissing     = localized.NewSentinel(clitext.HostFaultPersonIDMissing, "herrscher: name the person, for example `herrscher person add sam`")
	errPersonIDInvalid     = localized.NewSentinel(clitext.HostFaultPersonIDInvalid, "herrscher: a person identifier has no space and no colon, for example sam")
	errPersonIdentityBad   = localized.NewSentinel(clitext.HostFaultPersonIdentityBad, "herrscher: an identity is local, or a kind and an id, such as chat:189234")
	errPersonNeedsOperator = localized.NewSentinel(clitext.HostFaultPersonOperator, "herrscher: the person verbs are run by the owner or the operator only; until a role is granted, only the local owner runs them")
	errIdentityUnlinked    = localized.NewSentinel(clitext.HostFaultIdentityUnlinked, "herrscher: this identity is not linked to a person, so it acts for nobody; link it with `herrscher person link <person> <identity>`")
)

func addPersonCommands(reg *cli.Registry, messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State) error {
	{
		var verbs cli.Declared
		verbs.Add(personAddVerb(messages, cliMessages, lang, store))
		verbs.Add(personLinkVerb(messages, cliMessages, lang, store))
		verbs.Add(personListVerb(cliMessages, lang, store))
		return verbs.AddTo(reg)
	}
}

func personAddVerb(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State) (contracts.Cmd, error) {
	return contracts.New("person", "add").Access("person", contracts.LevelAdmin).
		Help(clitext.CmdHelpPersonAdd).
		ValueParam("id", clitext.CmdParamPersonID, false).
		Do(func(_ context.Context, in contracts.Input) (contracts.Result, error) {
			return cli.Data(addPerson(cliMessages, lang(), store, messages, in))
		})
}

func addPerson(cliMessages *clitext.Messages, lang i18n.Language, store *state.State, messages *hostMessages, input contracts.Input) (string, error) {
	personID, err := personIDOperand(input)
	if err != nil {
		return "", err
	}
	if err := store.AddPerson(state.Person{ID: personID, Name: personID, Identities: nil}); err != nil {
		return "", personStoreError(messages, err, personID)
	}
	return replyText(cliMessages, lang).Text(clitext.HostPersonAdded, clitext.Params{clitext.ParamID: personID}), nil
}

func personLinkVerb(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State) (contracts.Cmd, error) {
	return contracts.New("person", "link").Access("person", contracts.LevelAdmin).
		Help(clitext.CmdHelpPersonLink).
		ValueParam("id", clitext.CmdParamPersonID, false).
		Do(func(_ context.Context, in contracts.Input) (contracts.Result, error) {
			return cli.Data(linkPerson(cliMessages, lang(), store, messages, in))
		})
}

func linkPerson(cliMessages *clitext.Messages, lang i18n.Language, store *state.State, messages *hostMessages, input contracts.Input) (string, error) {
	personID, err := personIDOperand(input)
	if err != nil {
		return "", err
	}
	identities := linkOperands(input)
	if len(identities) == 0 {
		return "", errPersonIdentityBad
	}
	for _, identity := range identities {
		if !validIdentity(identity) {
			return "", errPersonIdentityBad
		}
	}
	for _, identity := range identities {
		if owner, linked := store.PersonOf(identity); linked && owner != personID {
			return "", wrapHost(messages, state.ErrIdentityLinked, msgPersonIdentityLinked, map[string]any{nameParam: identity})
		}
	}
	person, err := store.LinkIdentities(personID, identities)
	if err != nil {
		return "", personStoreError(messages, err, personID)
	}
	return replyText(cliMessages, lang).Text(clitext.HostPersonLinked, clitext.Params{clitext.ParamID: person.ID, clitext.ParamIdentities: strings.Join(identities, ", ")}), nil
}

func personListVerb(cliMessages *clitext.Messages, lang languageSource, store *state.State) (contracts.Cmd, error) {
	return contracts.New("person", "list").Reads().
		Help(clitext.CmdHelpPersonList).
		Do(func(_ context.Context, in contracts.Input) (contracts.Result, error) {
			return cli.Data(listPeople(cliMessages, lang(), store, in.JSON))
		})
}

func listPeople(cliMessages *clitext.Messages, lang i18n.Language, store *state.State, asJSON bool) (string, error) {
	people := store.SnapshotPeople()
	if asJSON {
		body, err := json.Marshal(people)
		return string(body), err
	}
	var body strings.Builder
	for _, person := range people {
		row := replyText(cliMessages, lang).Text(clitext.HostPersonRow, clitext.Params{clitext.ParamID: person.ID, clitext.ParamName: person.Name, clitext.ParamIdentities: strings.Join(person.Identities, ", ")})
		body.WriteString(row + "\n")
	}
	return strings.TrimRight(body.String(), "\n"), nil
}

func personIDOperand(in contracts.Input) (string, error) {
	personID := strings.TrimSpace(firstOf(in.Get("id"), in.Rest))
	if personID == "" {
		return "", errPersonIDMissing
	}
	if strings.ContainsAny(personID, " \t\n:") {
		return "", errPersonIDInvalid
	}
	return personID, nil
}

func linkOperands(input contracts.Input) []string {
	var out []string
	rest := input.Rest
	if strings.TrimSpace(input.Get("id")) == "" && len(rest) > 0 {
		rest = rest[1:]
	}
	for _, identity := range rest {
		if trimmed := strings.TrimSpace(identity); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func validIdentity(identity string) bool {
	if identity == authz.LocalPrincipal {
		return true
	}
	kind, id, found := strings.Cut(identity, ":")
	return found && kind != "" && id != "" && !strings.ContainsAny(identity, " \t\n")
}

func personStoreError(messages *hostMessages, err error, personID string) error {
	switch {
	case errors.Is(err, state.ErrPersonExists):
		return wrapHost(messages, err, msgPersonExists, map[string]any{nameParam: personID})
	case errors.Is(err, state.ErrUnknownPerson):
		return wrapHost(messages, err, msgPersonUnknown, map[string]any{nameParam: personID})
	}
	return err
}
