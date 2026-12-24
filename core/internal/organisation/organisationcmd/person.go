package organisationcmd

import (
	"context"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	errPersonIDMissing   = localized.NewSentinel(clitext.HostFaultPersonIDMissing, "herrscher: name the person, for example `herrscher person add sam`")
	errPersonIDInvalid   = localized.NewSentinel(clitext.HostFaultPersonIDInvalid, "herrscher: a person identifier has no space and no colon, for example sam")
	errPersonIdentityBad = localized.NewSentinel(clitext.HostFaultPersonIdentityBad, "herrscher: an identity is local, or a kind and an id, such as chat:189234")
)

const listSeparator = ", "

func (c commands) addPerson(_ context.Context, input contracts.Input) (contracts.Result, error) {
	id, err := personOperand(input)
	if err != nil {
		return contracts.Result{}, err
	}
	if err := c.People.AddPerson(organisation.Person{ID: id, Name: id}); err != nil {
		return contracts.Result{}, err
	}
	return c.said(clitext.HostPersonAdded, clitext.Params{clitext.ParamID: id}), nil
}

func (c commands) linkPerson(_ context.Context, input contracts.Input) (contracts.Result, error) {
	id, err := personOperand(input)
	if err != nil {
		return contracts.Result{}, err
	}
	identities, err := identityOperands(input)
	if err != nil {
		return contracts.Result{}, err
	}
	person, err := c.People.LinkIdentities(id, identities)
	if err != nil {
		return contracts.Result{}, err
	}
	return c.said(clitext.HostPersonLinked, clitext.Params{clitext.ParamID: person.ID, clitext.ParamIdentities: strings.Join(identities, listSeparator)}), nil
}

func (c commands) listPeople(context.Context, contracts.Input) (contracts.Result, error) {
	people := c.People.SnapshotPeople()
	return cli.Rendered(people, func(messages *clitext.Messages, lang i18n.Language) (string, error) {
		rows := make([]string, 0, len(people))
		for _, person := range people {
			rows = append(rows, messages.For(lang).Text(clitext.HostPersonRow, clitext.Params{
				clitext.ParamID:         person.ID,
				clitext.ParamName:       person.Name,
				clitext.ParamIdentities: strings.Join(person.Identities, listSeparator),
			}))
		}
		return strings.Join(rows, "\n"), nil
	}), nil
}

func personOperand(input contracts.Input) (string, error) {
	id := cli.FirstOperand(input.Get(paramID), input.Rest)
	if id == "" {
		return "", errPersonIDMissing
	}
	if !organisation.ValidName(id) {
		return "", errPersonIDInvalid
	}
	return id, nil
}

func identityOperands(input contracts.Input) ([]string, error) {
	rest := input.Rest
	if strings.TrimSpace(input.Get(paramID)) == "" && len(rest) > 0 {
		rest = rest[1:]
	}
	var identities []string
	for _, word := range rest {
		identity := strings.TrimSpace(word)
		if identity == "" {
			continue
		}
		if !organisation.ValidIdentity(identity) {
			return nil, errPersonIdentityBad
		}
		identities = append(identities, identity)
	}
	if len(identities) == 0 {
		return nil, errPersonIdentityBad
	}
	return identities, nil
}
