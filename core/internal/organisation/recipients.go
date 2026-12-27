package organisation

import (
	"context"
	"errors"
	"strings"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

// ErrTarget reports a target that names no organisation.
var ErrTarget = localized.NewSentinel(clitext.HostFaultOrgTargetWrong, "herrscher: the move target is an organisation written org:<name>")

// Holdings gives connections to the organisations. MoveConnectionToOrg fails with ErrAlreadyOwns when the organisation has the connection already.
type Holdings interface {
	RequireOrgRole(org, person string, required Role) error
	MoveConnectionToOrg(connID, org string) error
}

// RecipientsNeeds is what the reception of connections is built from. Acting is the person the caller acts for.
type RecipientsNeeds struct {
	Messages *clitext.Messages
	Holdings Holdings
	Acting   func(ctx context.Context) (string, error)
}

// Recipients receives the connections given to the organisations, each written as the owner it becomes.
type Recipients struct {
	needs RecipientsNeeds
}

// NewRecipients builds the reception over what it needs.
func NewRecipients(needs RecipientsNeeds) *Recipients {
	return &Recipients{needs: needs}
}

// Named reads the owner a target designates, and fails with ErrTarget when it is no organisation.
func (r *Recipients) Named(target string) (string, error) {
	org, isOrg := OfOwner(strings.TrimSpace(target))
	if !isOrg || org == "" {
		return "", r.needs.Messages.CausedFailure(i18n.English, ErrTarget, clitext.OrgTargetInvalid, nil)
	}
	return Owner(org), nil
}

// Admits refuses a caller who does not administer the organisation.
func (r *Recipients) Admits(ctx context.Context, owner string) error {
	org, _ := OfOwner(owner)
	person, err := r.needs.Acting(ctx)
	if err != nil {
		return err
	}
	return Explain(r.needs.Messages, r.needs.Holdings.RequireOrgRole(org, person, RoleAdmin))
}

// Receive gives the connection to the organisation.
func (r *Recipients) Receive(connID, owner string) error {
	org, _ := OfOwner(owner)
	err := r.needs.Holdings.MoveConnectionToOrg(connID, org)
	if errors.Is(err, ErrAlreadyOwns) {
		return r.needs.Messages.CausedFailure(i18n.English, err, clitext.OrgConnectionInOrg, map[string]any{clitext.ParamID: connID, clitext.ParamName: org})
	}
	return err
}
