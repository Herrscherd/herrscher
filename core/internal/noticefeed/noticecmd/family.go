// Package noticecmd declares the notice commands.
package noticecmd

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/noticefeed"
)

const familyName = "notice"

// Feed holds the last announcements, the oldest first.
type Feed interface {
	Recent() []noticefeed.Announcement
}

// People tells for whom a caller acts, and whether a session descends from another one.
type People interface {
	Acting(principal authz.Principal) string
	InSubtree(caller, target string) bool
}

// Needs is what the notice commands work with.
type Needs struct {
	Feed   Feed
	People People
}

// Family returns the notice family.
func Family(needs Needs) (command.FamilyNode, error) {
	var failures []error
	name := func(text string) command.Name { return cli.TreeName(text, &failures) }
	node := command.Family(
		name(familyName), contracts.RoleMember,
		command.Leaf(name("list"), contracts.EffectRead, needs.list).Role(contracts.RoleViewer),
	).Sessions(command.SessionNever).Stewards(command.SessionNever)
	if len(failures) > 0 {
		return command.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func (n Needs) list(ctx context.Context, _ command.Input) (contracts.Result, error) {
	var shown listing
	for _, announced := range n.Feed.Recent() {
		if n.visible(ctx, announced) {
			shown.entries = append(shown.entries, entryOf(announced))
		}
	}
	return contracts.DataResult(shown), nil
}

func (n Needs) visible(ctx context.Context, announced noticefeed.Announcement) bool {
	principal := authz.PrincipalFrom(ctx)
	if announced.Session == "" {
		return principal.Session == ""
	}
	if principal.Session != "" && !n.People.InSubtree(principal.Session, announced.Session) {
		return false
	}
	person := n.People.Acting(principal)
	if person != "" && announced.Owner == person {
		return true
	}
	return authz.HolderFrom(ctx) == authz.Human(authz.RoleOwner)
}
