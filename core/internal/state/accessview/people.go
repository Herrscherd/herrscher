// Package accessview answers, from the stored sessions, people and roles, who acts and what they may see.
package accessview

import (
	"context"
	"slices"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

// People reads who the stored people and sessions are. Without a store it knows nobody and links nobody.
type People struct {
	store *state.State
}

// Of returns the people a store holds. The store may be nil.
func Of(store *state.State) People {
	return People{store: store}
}

// Actor returns the person or the session a principal acts as.
func (p People) Actor(principal authz.Principal) (authz.Actor, error) {
	if principal.Session != "" {
		return p.store.ActorOfPrincipal(authz.SessionPrincipal(principal.Session).ID)
	}
	return p.store.ActorOfPrincipal(principal.ID)
}

// Acting returns the person a principal acts for, or nothing when it is the local operator or no known person.
func (p People) Acting(principal authz.Principal) string {
	if p.store == nil || principal.ID == authz.LocalPrincipal {
		return ""
	}
	actor, err := p.Actor(principal)
	if err != nil {
		return ""
	}
	return actor.Person
}

// Required returns the person a principal acts for, and fails when there is none.
func (p People) Required(principal authz.Principal) (string, error) {
	actor, err := p.Actor(principal)
	if err != nil {
		return "", err
	}
	if err := actor.RequireLinked(); err != nil {
		return "", err
	}
	return actor.Person, nil
}

// Linked returns the person an identity belongs to.
func (p People) Linked(identity string) (string, bool) {
	if p.store == nil {
		return "", false
	}
	return p.store.PersonOf(identity)
}

// LinkOwner makes an identity one of the local person's.
func (p People) LinkOwner(identity string) error {
	if p.store == nil {
		return nil
	}
	_, err := p.store.LinkIdentities(authz.LocalPersonID, []string{identity})
	return err
}

// OwnerOf returns the person a session belongs to.
func (p People) OwnerOf(session string) string {
	if p.store == nil {
		return ""
	}
	return p.store.PersonOfSession(session)
}

// Guest reports whether a session was opened by someone linked to no person.
func (p People) Guest(session string) bool {
	return p.store != nil && p.store.IsGuestSession(session)
}

// Listed reports whether the caller may see a session, or what belongs to it, in a list.
func (p People) Listed(ctx context.Context, session string) bool {
	principal := authz.PrincipalFrom(ctx)
	if principal.Session != "" && !p.InSubtree(principal.Session, session) {
		return false
	}
	return authz.PersonVisibleInList(authz.HolderFrom(ctx), p.Acting(principal), p.OwnerOf(session))
}

// InSubtree reports whether target is the session caller, or one it delegated at any depth.
func (p People) InSubtree(caller, target string) bool {
	return slices.Contains(p.lineage(target), caller)
}

func (p People) lineage(target string) []string {
	lineage := []string{target}
	if p.store == nil {
		return lineage
	}
	parents := make(map[string]string)
	sessions := p.store.SnapshotSessions()
	for index := range sessions {
		parents[sessions[index].Name] = sessions[index].Parent
	}
	for {
		parent, ok := parents[lineage[len(lineage)-1]]
		if !ok || parent == "" || slices.Contains(lineage, parent) {
			return lineage
		}
		lineage = append(lineage, parent)
	}
}
