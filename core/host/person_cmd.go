package host

import (
	"context"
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

const (
	paramPersonID  = "id"
	personResource = contracts.Resource(nsPerson)
)

type personFamily struct {
	messages    *clitext.Messages
	cliMessages *clitext.Messages
	lang        languageSource
	store       *state.State
}

func mountPersonFamily(reg *cli.Registry, family personFamily) error {
	node, err := family.node()
	if err != nil {
		return err
	}
	return reg.MountNative(node)
}

func (f personFamily) node() (contracts.FamilyNode, error) {
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	node := contracts.Family(
		name(nsPerson), contracts.RoleOperator,
		contracts.Leaf(name("add"), contracts.EffectAdmin, f.addRun).HumanDecides(alwaysHuman).Access(personResource).
			ValueParam(paramPersonID, clitext.CmdParamPersonID, false),
		contracts.Leaf(name("link"), contracts.EffectAdmin, f.linkRun).HumanDecides(alwaysHuman).Access(personResource).
			ValueParam(paramPersonID, clitext.CmdParamPersonID, false),
		contracts.Leaf(name("list"), contracts.EffectRead, f.listRun),
	).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever).RoleRefusal(string(errPersonNeedsOperator.Key()))
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func (f personFamily) addRun(_ context.Context, in contracts.Input) (contracts.Result, error) {
	return cli.Data(addPerson(f.cliMessages, f.lang(), f.store, f.messages, in))
}

func (f personFamily) linkRun(_ context.Context, in contracts.Input) (contracts.Result, error) {
	return cli.Data(linkPerson(f.cliMessages, f.lang(), f.store, f.messages, in))
}

func (f personFamily) listRun(_ context.Context, _ contracts.Input) (contracts.Result, error) {
	return contracts.DataResult(peopleListing(f.store.SnapshotPeople())), nil
}

func addPerson(cliMessages *clitext.Messages, lang i18n.Language, store *state.State, messages *clitext.Messages, input contracts.Input) (string, error) {
	personID, err := personIDOperand(input)
	if err != nil {
		return "", err
	}
	if err := store.AddPerson(state.Person{ID: personID, Name: personID, Identities: nil}); err != nil {
		return "", personStoreError(messages, err, personID)
	}
	return cliMessages.For(lang).Text(clitext.HostPersonAdded, clitext.Params{clitext.ParamID: personID}), nil
}

func linkPerson(cliMessages *clitext.Messages, lang i18n.Language, store *state.State, messages *clitext.Messages, input contracts.Input) (string, error) {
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
			return "", messages.CausedFailure(i18n.English, state.ErrIdentityLinked, clitext.PersonIdentityLinked, map[string]any{clitext.ParamName: identity})
		}
	}
	person, err := store.LinkIdentities(personID, identities)
	if err != nil {
		return "", personStoreError(messages, err, personID)
	}
	return cliMessages.For(lang).Text(clitext.HostPersonLinked, clitext.Params{clitext.ParamID: person.ID, clitext.ParamIdentities: strings.Join(identities, ", ")}), nil
}

type peopleListing []state.Person

func (people peopleListing) RenderText(cliMessages *clitext.Messages, lang i18n.Language) (string, error) {
	var body strings.Builder
	for _, person := range people {
		row := cliMessages.For(lang).Text(clitext.HostPersonRow, clitext.Params{clitext.ParamID: person.ID, clitext.ParamName: person.Name, clitext.ParamIdentities: strings.Join(person.Identities, ", ")})
		body.WriteString(row + "\n")
	}
	return strings.TrimRight(body.String(), "\n"), nil
}

func personIDOperand(in contracts.Input) (string, error) {
	personID := strings.TrimSpace(firstOf(in.Get(paramPersonID), in.Rest))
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
	if strings.TrimSpace(input.Get(paramPersonID)) == "" && len(rest) > 0 {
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

func personStoreError(messages *clitext.Messages, err error, personID string) error {
	switch {
	case errors.Is(err, state.ErrPersonExists):
		return messages.CausedFailure(i18n.English, err, clitext.PersonExists, map[string]any{clitext.ParamName: personID})
	case errors.Is(err, state.ErrUnknownPerson):
		return messages.CausedFailure(i18n.English, err, clitext.PersonUnknown, map[string]any{clitext.ParamName: personID})
	}
	return err
}
