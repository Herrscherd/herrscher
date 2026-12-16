package state

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher/core/internal/authz"
)

// LocalPersonID is the person who runs this machine, created on the first start.
const LocalPersonID = "local"

var (
	// ErrPersonExists reports an add of a person identifier that is already registered.
	ErrPersonExists = errors.New("the person is already registered")
	// ErrUnknownPerson reports a link to a person that is not registered.
	ErrUnknownPerson = errors.New("no such person")
	// ErrIdentityLinked reports an identity that another person already holds.
	ErrIdentityLinked = errors.New("the identity is already linked to a person")
	// ErrCallerUnlinked reports a caller that is linked to no person and holds no project right.
	ErrCallerUnlinked = errors.New("the caller is linked to no person and holds no project right")
)

// Person is someone the daemon acts for: sessions, approvals and identities belong to a person.
type Person struct {
	ID         string   `json:"id"`
	Name       string   `json:"name,omitempty"`
	Identities []string `json:"identities,omitempty"`
}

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
func (s *State) SnapshotPeople() []Person {
	s.mu.Lock()
	defer s.mu.Unlock()
	return clonePeople(s.People)
}

func clonePeople(people []Person) []Person {
	out := make([]Person, len(people))
	for idx := range people {
		out[idx] = people[idx]
		out[idx].Identities = slices.Clone(people[idx].Identities)
	}
	return out
}

// FindPerson returns the person with the given identifier.
func (s *State) FindPerson(person string) (Person, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if idx := s.personIndexLocked(person); idx >= 0 {
		return s.People[idx], true
	}
	return Person{}, false
}

// PersonOf returns the person holding identity, if one does.
func (s *State) PersonOf(identity string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.personOfLocked(identity)
}

func sessionActorLocked(sess Session) Actor {
	return Actor{Principal: authz.SessionPrefix + sess.Name, Person: sessionPersonLocked(sess), Guest: sess.Guest}
}

func sessionPersonLocked(sess Session) string {
	if sess.Guest {
		return ""
	}
	return sess.Person
}

// Actor is the caller of a state operation: its principal, the person it acts for (empty when it is linked to no person), and whether it is a guest. A session opened by a session of a guest is a guest too.
type Actor struct {
	Principal string
	Person    string
	Guest     bool
}

// SessionOwner is the person a session opened by the actor belongs to: nobody for a guest, the local person when the actor is linked to none, and the actor's person otherwise.
func (actor Actor) SessionOwner() string {
	switch {
	case actor.Guest:
		return ""
	case actor.Person == "":
		return LocalPersonID
	default:
		return actor.Person
	}
}

// PersonActor is the actor of a person acting under their own name.
func PersonActor(person string) Actor {
	return Actor{Principal: person, Person: person}
}

// Linked reports whether the actor acts for a registered person.
func (actor Actor) Linked() bool {
	return actor.Person != ""
}

// IsLocal reports whether the actor acts for the person who runs this machine.
func (actor Actor) IsLocal() bool {
	return actor.Person == LocalPersonID
}

// RequireLinked refuses an actor that acts for no person with ErrCallerUnlinked.
func (actor Actor) RequireLinked() error {
	if actor.Linked() {
		return nil
	}
	return fmt.Errorf("%w: %q", ErrCallerUnlinked, actor.Principal)
}

const unlinkedLabelPrefix = "principal:"

// Label names the actor in journals and as the creator of a schedule: its person when linked, its principal otherwise, prefixed so that no principal can pass for a person.
func (actor Actor) Label() string {
	if actor.Linked() {
		return actor.Person
	}
	return unlinkedLabelPrefix + actor.Principal
}

// ActorOfPrincipal resolves the actor behind a principal: the person the local socket is linked to, the local person by default, the person a session or an identity belongs to, and nobody otherwise.
func (s *State) ActorOfPrincipal(principal string) (Actor, error) {
	if principal == "" {
		return Actor{}, ErrCallerUnlinked
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.actorOfPrincipalLocked(principal), nil
}

func (s *State) actorOfPrincipalLocked(principal string) Actor {
	actor := Actor{Principal: principal}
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

func (s *State) creatorActorLocked(creator string) Actor {
	if principal, unlinked := strings.CutPrefix(creator, unlinkedLabelPrefix); unlinked {
		return s.actorOfPrincipalLocked(principal)
	}
	if s.personIndexLocked(creator) >= 0 {
		return PersonActor(creator)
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
func (s *State) AddPerson(person Person) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.personIndexLocked(person.ID) >= 0 {
		return fmt.Errorf("%w: %q", ErrPersonExists, person.ID)
	}
	for _, identity := range person.Identities {
		if owner, linked := s.personOfLocked(identity); linked {
			return fmt.Errorf("%w: %q belongs to %q", ErrIdentityLinked, identity, owner)
		}
	}
	previous := clonePeople(s.People)
	s.People = append(s.People, person)
	return s.saveOrRevertLocked(func() { s.People = previous })
}

// LinkIdentities adds identities to the person named id, skipping those it already holds.
func (s *State) LinkIdentities(person string, identities []string) (Person, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := s.personIndexLocked(person)
	if idx < 0 {
		return Person{}, fmt.Errorf("%w: %q", ErrUnknownPerson, person)
	}
	for _, identity := range identities {
		if owner, linked := s.personOfLocked(identity); linked && owner != person {
			return Person{}, fmt.Errorf("%w: %q belongs to %q", ErrIdentityLinked, identity, owner)
		}
	}
	previous := clonePeople(s.People)
	for _, identity := range identities {
		if !slices.Contains(s.People[idx].Identities, identity) {
			s.People[idx].Identities = append(s.People[idx].Identities, identity)
		}
	}
	return s.People[idx], s.saveOrRevertLocked(func() { s.People = previous })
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
	return LocalPersonID
}

func (s *State) personOfLocked(identity string) (string, bool) {
	for idx := range s.People {
		if slices.Contains(s.People[idx].Identities, identity) {
			return s.People[idx].ID, true
		}
	}
	return "", false
}

func newPeople() []Person {
	return []Person{{ID: LocalPersonID, Name: LocalPersonID, Identities: []string{LocalPersonID}}}
}

func (s *State) checkRolesLocked(path string) error {
	for principal, assignment := range s.Roles {
		if !assignableTo(principal, assignment.Role) {
			return &UnknownRoleError{Path: path, Principal: principal, Role: assignment.Role}
		}
	}
	return nil
}

func assignableTo(principal, name string) bool {
	if strings.HasPrefix(principal, authz.SessionPrefix) {
		return authz.Known(name)
	}
	return authz.Grantable(name)
}
