package state

import (
	"slices"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/connection"
)

// PutAccessGrant stores an answer to an access question, replacing an earlier answer of the same kind and level for the same connection and person. A denial also drops the once grants of that person on the connection, and every expired answer is dropped.
func (s *State) PutAccessGrant(grant connection.Grant, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.rightOnLocked(grant.Connection, grant.Person).Kept {
		return connection.ErrNotMember
	}
	previous := slices.Clone(s.AccessGrants)
	s.AccessGrants = liveGrants(append(withoutSupersededGrants(s.AccessGrants, grant), grant), now)
	return s.saveOrRevertLocked(func() { s.AccessGrants = previous })
}

// TakeOnceGrant spends the once grant of a person on a connection at a level, when one is still valid, and returns the grant it spent.
func (s *State) TakeOnceGrant(connID, person string, level contracts.Level, now time.Time) (connection.Grant, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := slices.IndexFunc(s.AccessGrants, func(grant connection.Grant) bool {
		return grant.Kind == connection.GrantOnce && grant.Connection == connID && grant.Person == person && grant.Level == level && now.Before(grant.Expires)
	})
	if idx < 0 {
		return connection.Grant{}, false, nil
	}
	spent := s.AccessGrants[idx]
	previous := slices.Clone(s.AccessGrants)
	s.AccessGrants = liveGrants(slices.Delete(s.AccessGrants, idx, idx+1), now)
	if err := s.saveOrRevertLocked(func() { s.AccessGrants = previous }); err != nil {
		return connection.Grant{}, false, err
	}
	return spent, true, nil
}

// RestoreOnceGrant gives back a once grant that a lease spent but could not use. It is dropped instead when the person no longer keeps the connection or has been refused it since.
func (s *State) RestoreOnceGrant(grant connection.Grant, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.rightOnLocked(grant.Connection, grant.Person).Kept || s.deniedLocked(grant.Connection, grant.Person, now) {
		return nil
	}
	previous := slices.Clone(s.AccessGrants)
	s.AccessGrants = liveGrants(append(withoutSupersededGrants(s.AccessGrants, grant), grant), now)
	return s.saveOrRevertLocked(func() { s.AccessGrants = previous })
}

// AccessDenied reports whether a person is refused a connection by an answer that has not expired yet.
func (s *State) AccessDenied(connID, person string, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.deniedLocked(connID, person, now)
}

func (s *State) deniedLocked(connID, person string, now time.Time) bool {
	return slices.ContainsFunc(s.AccessGrants, func(grant connection.Grant) bool {
		return grant.Kind == connection.GrantDenied && grant.Connection == connID && grant.Person == person && now.Before(grant.Expires)
	})
}

func (s *State) clearDenialLocked(connID, person string) {
	s.AccessGrants = slices.DeleteFunc(s.AccessGrants, func(grant connection.Grant) bool {
		return grant.Kind == connection.GrantDenied && grant.Connection == connID && grant.Person == person
	})
}

func withoutSupersededGrants(grants []connection.Grant, grant connection.Grant) []connection.Grant {
	kept := slices.DeleteFunc(grants, func(held connection.Grant) bool {
		return held.Connection == grant.Connection && held.Person == grant.Person && held.Kind == grant.Kind && held.Level == grant.Level
	})
	if grant.Kind != connection.GrantDenied {
		return kept
	}
	return slices.DeleteFunc(kept, func(held connection.Grant) bool {
		return held.Kind == connection.GrantOnce && held.Connection == grant.Connection && held.Person == grant.Person
	})
}

func liveGrants(grants []connection.Grant, now time.Time) []connection.Grant {
	return slices.DeleteFunc(grants, func(grant connection.Grant) bool {
		return !now.Before(grant.Expires)
	})
}
