package organisation

import (
	"context"
	"time"
)

// Store keeps the organisations and their invitations. Its refusals are those of this package. RequireOrgRole refuses a person who holds neither the role nor a higher one, and ConnectionsOfOrg lists the connections an organisation owns.
type Store interface {
	CreateOrg(name, creator string) error
	FindOrg(name string) (Org, bool)
	RequireOrgRole(org, person string, required Role) error
	IssueInvite(org string, role Role, issuer, digest string, expires, now time.Time) error
	AcceptInvite(digest, person string, now time.Time) (Org, Role, error)
	RemoveOrgMember(org, person string) error
	ConnectionsOfOrg(org string) []string
}

// Leases ends the access a person was lent to a connection.
type Leases interface {
	RevokePerson(connection, person string) int
}

// Needs is everything the organisations are run with. Acting is the person the caller acts for. Leave takes a person out of an organisation, unless it would leave behind something the organisation holds. Turns lists the paid turns of a period, the default one when it is empty.
type Needs struct {
	Store  Store
	Leases Leases
	Acting func(ctx context.Context) (string, error)
	Leave  func(ctx context.Context, org, person string) error
	Turns  func(period string) ([]Turn, error)
	Now    func() time.Time
}

// Organisations runs what a person asks of an organisation, under the role they hold in it.
type Organisations struct {
	needs Needs
}

// New returns the organisations run with needs.
func New(needs Needs) *Organisations {
	return &Organisations{needs: needs}
}

// Create registers an organisation the caller administers.
func (o *Organisations) Create(ctx context.Context, name string) error {
	person, err := o.needs.Acting(ctx)
	if err != nil {
		return err
	}
	return o.needs.Store.CreateOrg(name, person)
}

// Invitation is an invitation just issued. The token is shown once and never kept.
type Invitation struct {
	Token   string
	Expires time.Time
}

// Invite issues an invitation to join the organisation with the role. Only an admin invites.
func (o *Organisations) Invite(ctx context.Context, name string, role Role) (Invitation, error) {
	person, err := o.member(ctx, name, RoleAdmin)
	if err != nil {
		return Invitation{}, err
	}
	token, err := NewInviteToken()
	if err != nil {
		return Invitation{}, err
	}
	now := o.needs.Now()
	expires := now.Add(inviteLife)
	if err := o.needs.Store.IssueInvite(name, role, person, InviteDigest(token), expires, now); err != nil {
		return Invitation{}, err
	}
	return Invitation{Token: token, Expires: expires}, nil
}

// Join spends an invitation and returns the organisation the caller joined and the role they hold in it.
func (o *Organisations) Join(ctx context.Context, token string) (Org, Role, error) {
	person, err := o.needs.Acting(ctx)
	if err != nil {
		return Org{}, "", err
	}
	return o.needs.Store.AcceptInvite(InviteDigest(token), person, o.needs.Now())
}

// Members lists the members of the organisation to one of them.
func (o *Organisations) Members(ctx context.Context, name string) ([]Member, error) {
	if _, err := o.member(ctx, name, RoleMember); err != nil {
		return nil, err
	}
	org, found := o.needs.Store.FindOrg(name)
	if !found {
		return nil, Unknown(name)
	}
	return org.Members, nil
}

// Leave takes the caller out of the organisation and ends the access they were lent to its connections.
func (o *Organisations) Leave(ctx context.Context, name string) error {
	person, err := o.needs.Acting(ctx)
	if err != nil {
		return err
	}
	if err := o.needs.Leave(ctx, name, person); err != nil {
		return err
	}
	o.revoke(name, person)
	return nil
}

// Remove takes a member out of the organisation and ends the access they were lent to its connections. Only an admin removes.
func (o *Organisations) Remove(ctx context.Context, name, member string) error {
	if _, err := o.member(ctx, name, RoleAdmin); err != nil {
		return err
	}
	if err := o.needs.Store.RemoveOrgMember(name, member); err != nil {
		return err
	}
	o.revoke(name, member)
	return nil
}

// Usage reports what the connections of the organisation were used for. A member who does not administer it reads their own turns alone.
func (o *Organisations) Usage(ctx context.Context, name string, query UsageQuery) (UsageReport, error) {
	person, err := o.member(ctx, name, RoleMember)
	if err != nil {
		return UsageReport{}, err
	}
	reserved := o.needs.Store.RequireOrgRole(name, person, RoleAdmin)
	if reserved != nil {
		if query.Member != "" && query.Member != person {
			return UsageReport{}, reserved
		}
		query.Member = person
	}
	turns, err := o.needs.Turns(query.Period)
	if err != nil {
		return UsageReport{}, err
	}
	report := usageOf(name, turns, o.needs.Store.ConnectionsOfOrg(name), query.Member)
	if reserved != nil {
		report.Connections = nil
	}
	return report, nil
}

func (o *Organisations) member(ctx context.Context, name string, required Role) (string, error) {
	person, err := o.needs.Acting(ctx)
	if err != nil {
		return "", err
	}
	return person, o.needs.Store.RequireOrgRole(name, person, required)
}

func (o *Organisations) revoke(name, person string) {
	for _, connection := range o.needs.Store.ConnectionsOfOrg(name) {
		o.needs.Leases.RevokePerson(connection, person)
	}
}
