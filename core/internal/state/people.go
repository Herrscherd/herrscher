package state

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
)

// UnknownRoleError reports a state file that gives a principal a role this build does not define.
type UnknownRoleError struct {
	Path      string
	Principal string
	Role      string
}

// Error names the principal and the role the state file gave it.
func (e *UnknownRoleError) Error() string {
	return fmt.Sprintf("state file %s gives %q the role %q, which this build does not define", e.Path, e.Principal, e.Role)
}

// SnapshotPeople returns a copy of the registered people.
func (s *State) SnapshotPeople() []organisation.Person {
	s.mu.Lock()
	defer s.mu.Unlock()
	return clonePeople(s.People)
}

func clonePeople(people []organisation.Person) []organisation.Person {
	out := make([]organisation.Person, len(people))
	for idx := range people {
		out[idx] = people[idx].Clone()
	}
	return out
}

// FindPerson returns the person with the given identifier.
func (s *State) FindPerson(person string) (organisation.Person, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if idx := s.personIndexLocked(person); idx >= 0 {
		return s.People[idx], true
	}
	return organisation.Person{}, false
}

// PersonOf returns the person holding identity, if one does.
func (s *State) PersonOf(identity string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.personOfLocked(identity)
}

func sessionActorLocked(sess Session) authz.Actor {
	return authz.Actor{Principal: authz.SessionPrefix + sess.Name, Person: sessionPersonLocked(sess), Guest: sess.Guest}
}

func sessionPersonLocked(sess Session) string {
	if sess.Guest {
		return ""
	}
	return sess.Person
}

// ActorOfPrincipal resolves the actor behind a principal: the person the local socket is linked to, the local person by default, the person a session or an identity belongs to, and nobody otherwise.
func (s *State) ActorOfPrincipal(principal string) (authz.Actor, error) {
	if principal == "" {
		return authz.Actor{}, authz.ErrCallerUnlinked
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.actorOfPrincipalLocked(principal), nil
}

func (s *State) actorOfPrincipalLocked(principal string) authz.Actor {
	actor := authz.Actor{Principal: principal}
	switch {
	case principal == authz.LocalPrincipal:
		actor.Person = s.localPersonLocked()
	case strings.HasPrefix(principal, authz.SessionPrefix):
		if idx, ok := s.sessionIndexLocked(strings.TrimPrefix(principal, authz.SessionPrefix)); ok {
			return sessionActorLocked(s.Sessions[idx])
		}
	default:
		actor.Person, _ = s.personOfLocked(principal)
		actor.Guest = actor.Person == "" && !strings.HasPrefix(principal, authz.DevicePrefix)
	}
	return actor
}

func (s *State) creatorActorLocked(creator string) authz.Actor {
	if principal, unlinked := authz.UnlinkedLabel(creator); unlinked {
		return s.actorOfPrincipalLocked(principal)
	}
	if s.personIndexLocked(creator) >= 0 {
		return authz.PersonActor(creator)
	}
	return s.actorOfPrincipalLocked(creator)
}

// PersonOfSession returns the person a session acts for, or empty for a guest session or when there is no such session.
func (s *State) PersonOfSession(name string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if idx, ok := s.sessionIndexLocked(name); ok {
		return sessionPersonLocked(s.Sessions[idx])
	}
	return ""
}

// IsGuestSession reports whether the session was opened by a gateway identity linked to no person.
func (s *State) IsGuestSession(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if idx, ok := s.sessionIndexLocked(name); ok {
		return s.Sessions[idx].Guest
	}
	return false
}

// AddPerson registers a person whose identities no other person holds.
func (s *State) AddPerson(person organisation.Person) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.personIndexLocked(person.ID) >= 0 {
		return &organisation.PersonError{Cause: organisation.ErrPersonExists, Person: person.ID}
	}
	if err := s.checkUnlinkedLocked(person.ID, person.Identities); err != nil {
		return err
	}
	previous := clonePeople(s.People)
	s.People = append(s.People, person)
	return s.saveOrRevertLocked(func() { s.People = previous })
}

// LinkIdentities adds identities to the person named id, skipping those it already holds.
func (s *State) LinkIdentities(person string, identities []string) (organisation.Person, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkUnlinkedLocked(person, identities); err != nil {
		return organisation.Person{}, err
	}
	idx := s.personIndexLocked(person)
	if idx < 0 {
		return organisation.Person{}, organisation.UnknownPerson(person)
	}
	previous := clonePeople(s.People)
	s.People[idx] = s.People[idx].Linked(identities)
	return s.People[idx], s.saveOrRevertLocked(func() { s.People = previous })
}

func (s *State) checkUnlinkedLocked(person string, identities []string) error {
	for _, identity := range identities {
		if owner, linked := s.personOfLocked(identity); linked && owner != person {
			return &organisation.PersonError{Cause: organisation.ErrIdentityLinked, Person: owner, Identity: identity}
		}
	}
	return nil
}

func (s *State) personIndexLocked(person string) int {
	for idx := range s.People {
		if s.People[idx].ID == person {
			return idx
		}
	}
	return -1
}

// LinkedPersonName is the name of the person linked to the local principal, empty when no person holds it.
func (s *State) LinkedPersonName() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	person, linked := s.personOfLocked(authz.LocalPrincipal)
	if !linked {
		return ""
	}
	return s.People[s.personIndexLocked(person)].Name
}

func (s *State) localPersonLocked() string {
	if person, linked := s.personOfLocked(authz.LocalPrincipal); linked {
		return person
	}
	return authz.LocalPersonID
}

func (s *State) personOfLocked(identity string) (string, bool) {
	for idx := range s.People {
		if slices.Contains(s.People[idx].Identities, identity) {
			return s.People[idx].ID, true
		}
	}
	return "", false
}

func newPeople() []organisation.Person {
	return []organisation.Person{{ID: authz.LocalPersonID, Name: authz.LocalPersonID, Identities: []string{authz.LocalPersonID}}}
}

func (s *State) checkRolesLocked(path string) error {
	for principal, assignment := range s.Roles {
		if _, err := authz.ParseAssignment(principal, assignment.Role); err != nil {
			return &UnknownRoleError{Path: path, Principal: principal, Role: assignment.Role}
		}
	}
	return nil
}
