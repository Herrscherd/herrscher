package host

import (
	"context"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection/relay"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/organisation/organisationcmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/accessview"
	"github.com/Herrscherd/herrscher/core/usage"
)

type organisationHost struct {
	messages *clitext.Messages
	lang     languageSource
	store    *state.State
	relay    *relay.Hub
	ledger   usage.Ledger
}

func mountOrganisations(reg *cli.Registry, host organisationHost) error {
	return organisationcmd.Mount(reg, organisationcmd.Needs{
		Messages: host.messages,
		Language: host.lang,
		People:   host.store,
		Organisations: organisation.New(organisation.Needs{
			Store:  host.store,
			Leases: host.relay,
			Acting: func(ctx context.Context) (string, error) {
				return actingPerson(ctx, host.messages, host.store)
			},
			Leave: func(ctx context.Context, org, person string) error {
				return leaveOrgHoldingSkills(ctx, host.messages, host.store, org, person)
			},
			Turns: host.turns,
			Now:   time.Now,
		}),
	})
}

func (h organisationHost) turns(period string) ([]organisation.Turn, error) {
	span := usage.DefaultRange()
	if period != "" {
		parsed, err := usage.ParseRange(period)
		if err != nil {
			return nil, err
		}
		span = parsed
	}
	records, err := h.ledger.Records(span)
	if err != nil {
		return nil, err
	}
	turns := make([]organisation.Turn, 0, len(records))
	for index := range records {
		record := &records[index]
		turns = append(turns, organisation.Turn{Connection: record.Connection, Person: record.Person, In: record.In, Out: record.Out, Cost: record.Cost})
	}
	return turns, nil
}

func actingPerson(ctx context.Context, messages *clitext.Messages, store *state.State) (string, error) {
	person, err := accessview.Of(store).Required(authz.PrincipalFrom(ctx))
	if err != nil {
		return "", messages.CausedFailure(i18n.English, organisation.ErrNotMember, clitext.OrgNoPerson, nil)
	}
	return person, nil
}
