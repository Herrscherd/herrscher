package host

import (
	"context"
	"errors"
	"strings"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/connection/relay"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/accessview"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	errOrgTargetWrong      = localized.NewSentinel(clitext.HostFaultOrgTargetWrong, "herrscher: the move target is an organisation written org:<name>")
	errConnectionMoveRight = localized.NewSentinel(clitext.HostFaultConnectionMove, "herrscher: moving a connection needs its owner, or an admin of the organisation that owns it: a share never moves one")
)

func moveConnection(ctx context.Context, messages *clitext.Messages, lang i18n.Language, store *state.State, routes *relay.Hub, connID, target string) (string, error) {
	org, err := orgTargetOf(messages, target)
	if err != nil {
		return "", err
	}
	if moveErr := requireMove(ctx, store, connID); moveErr != nil {
		return "", moveErr
	}
	person, err := actingPerson(ctx, messages, store)
	if err != nil {
		return "", err
	}
	if roleErr := store.RequireOrgRole(org, person, organisation.RoleAdmin); roleErr != nil {
		return "", organisation.Explain(messages, roleErr)
	}
	if err = store.MoveConnectionToOrg(connID, org); err != nil {
		if errors.Is(err, organisation.ErrAlreadyOwns) {
			return "", messages.CausedFailure(i18n.English, err, clitext.OrgConnectionInOrg, map[string]any{clitext.ParamID: connID, clitext.ParamName: org})
		}
		return "", connection.Explain(messages, err, connID)
	}
	routes.RevokeConnection(connID)
	return messages.For(lang).Text(clitext.HostConnectionMoved, clitext.Params{clitext.ParamID: connID, clitext.ParamOwner: organisation.Owner(org)}), nil
}

func requireMove(ctx context.Context, store *state.State, connID string) error {
	owner, err := accessview.Of(store).Owns(authz.PrincipalFrom(ctx))
	if err != nil {
		return err
	}
	if owner {
		return nil
	}
	person := accessview.Of(store).Acting(authz.PrincipalFrom(ctx))
	if person == "" || !store.RightOn(connID, person).Manages {
		return errConnectionMoveRight
	}
	return nil
}

func orgTargetOf(messages *clitext.Messages, raw string) (string, error) {
	org, isOrg := organisation.OfOwner(strings.TrimSpace(raw))
	if !isOrg || org == "" {
		return "", messages.CausedFailure(i18n.English, errOrgTargetWrong, clitext.OrgTargetInvalid, nil)
	}
	return org, nil
}
