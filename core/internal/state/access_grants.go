package state

import (
	"slices"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// The kinds of persisted answer to an access question: a grant spent by the next lease, or a refusal that stops the question from being asked again.
const (
	AccessGrantOnce   = "once"
	AccessGrantDenied = "denied"
)

// AccessGrant is a persisted answer to an access question, valid until Expires. A once grant is spent by the first lease of its level; a denial stops the question from being asked again until it expires.
type AccessGrant struct {
	Connection string          `json:"connection"`
	Person     string          `json:"person"`
	Kind       string          `json:"kind"`
	Level      contracts.Level `json:"level,omitempty"`
	Expires    time.Time       `json:"expires"`
}

// PutAccessGrant stores an answer to an access question, replacing an earlier answer of the same kind and level for the same connection and person. A denial also drops the once grants of that person on the connection, and every expired answer is dropped.
func (s *State) PutAccessGrant(grant AccessGrant, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.rightOnLocked(grant.Connection, grant.Person).Kept {
		return ErrConnectionNotMember
	}
	previous := slices.Clone(s.AccessGrants)
	s.AccessGrants = liveGrants(append(withoutSupersededGrants(s.AccessGrants, grant), grant), now)
	return s.saveOrRevertLocked(func() { s.AccessGrants = previous })
}

// TakeOnceGrant spends the once grant of a person on a connection at a level, when one is still valid, and returns the grant it spent.
func (s *State) TakeOnceGrant(connID, person string, level contracts.Level, now time.Time) (AccessGrant, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := slices.IndexFunc(s.AccessGrants, func(grant AccessGrant) bool {
		return grant.Kind == AccessGrantOnce && grant.Connection == connID && grant.Person == person && grant.Level == level && now.Before(grant.Expires)
	})
	if idx < 0 {
		return AccessGrant{}, false, nil
	}
	spent := s.AccessGrants[idx]
	previous := slices.Clone(s.AccessGrants)
	s.AccessGrants = liveGrants(slices.Delete(s.AccessGrants, idx, idx+1), now)
	if err := s.saveOrRevertLocked(func() { s.AccessGrants = previous }); err != nil {
		return AccessGrant{}, false, err
	}
	return spent, true, nil
}

// RestoreOnceGrant gives back a once grant that a lease spent but could not use. It is dropped instead when the person no longer keeps the connection or has been refused it since.
func (s *State) RestoreOnceGrant(grant AccessGrant, now time.Time) error {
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
	return slices.ContainsFunc(s.AccessGrants, func(grant AccessGrant) bool {
		return grant.Kind == AccessGrantDenied && grant.Connection == connID && grant.Person == person && now.Before(grant.Expires)
	})
}

func (s *State) clearDenialLocked(connID, person string) {
	s.AccessGrants = slices.DeleteFunc(s.AccessGrants, func(grant AccessGrant) bool {
		return grant.Kind == AccessGrantDenied && grant.Connection == connID && grant.Person == person
	})
}

func withoutSupersededGrants(grants []AccessGrant, grant AccessGrant) []AccessGrant {
	kept := slices.DeleteFunc(grants, func(held AccessGrant) bool {
		return held.Connection == grant.Connection && held.Person == grant.Person && held.Kind == grant.Kind && held.Level == grant.Level
	})
	if grant.Kind != AccessGrantDenied {
		return kept
	}
	return slices.DeleteFunc(kept, func(held AccessGrant) bool {
		return held.Kind == AccessGrantOnce && held.Connection == grant.Connection && held.Person == grant.Person
	})
}

func liveGrants(grants []AccessGrant, now time.Time) []AccessGrant {
	return slices.DeleteFunc(grants, func(grant AccessGrant) bool {
		return !now.Before(grant.Expires)
	})
}
