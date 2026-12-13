package state

import (
	"slices"
	"time"
)

// The kinds of persisted answer to an access question: a grant spent by the next lease, or a refusal that stops the question from being asked again.
const (
	AccessGrantOnce   = "once"
	AccessGrantDenied = "denied"
)

// AccessGrant is a persisted answer to an access question, valid until Expires. A once grant is spent by the first lease of its level; a denial stops the question from being asked again until it expires.
type AccessGrant struct {
	Connection string    `json:"connection"`
	Person     string    `json:"person"`
	Kind       string    `json:"kind"`
	Level      string    `json:"level,omitempty"`
	Expires    time.Time `json:"expires"`
}

// PutAccessGrant stores an answer to an access question, replacing an earlier answer of the same kind for the same connection and person.
func (s *State) PutAccessGrant(grant AccessGrant) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := slices.Clone(s.AccessGrants)
	s.AccessGrants = slices.DeleteFunc(s.AccessGrants, func(held AccessGrant) bool {
		return held.Connection == grant.Connection && held.Person == grant.Person && held.Kind == grant.Kind
	})
	s.AccessGrants = append(s.AccessGrants, grant)
	return s.saveOrRevertLocked(func() { s.AccessGrants = previous })
}

// TakeOnceGrant spends the once grant of a person on a connection at a level, when one is still valid, and reports whether it did.
func (s *State) TakeOnceGrant(connID, person, level string, now time.Time) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := slices.IndexFunc(s.AccessGrants, func(grant AccessGrant) bool {
		return grant.Kind == AccessGrantOnce && grant.Connection == connID && grant.Person == person && grant.Level == level && now.Before(grant.Expires)
	})
	if idx < 0 {
		return false, nil
	}
	previous := slices.Clone(s.AccessGrants)
	s.AccessGrants = slices.Delete(s.AccessGrants, idx, idx+1)
	if err := s.saveOrRevertLocked(func() { s.AccessGrants = previous }); err != nil {
		return false, err
	}
	return true, nil
}

// AccessDenied reports whether a person is refused a connection by an answer that has not expired yet.
func (s *State) AccessDenied(connID, person string, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.ContainsFunc(s.AccessGrants, func(grant AccessGrant) bool {
		return grant.Kind == AccessGrantDenied && grant.Connection == connID && grant.Person == person && now.Before(grant.Expires)
	})
}

func (s *State) clearDenialLocked(connID, person string) {
	s.AccessGrants = slices.DeleteFunc(s.AccessGrants, func(grant AccessGrant) bool {
		return grant.Kind == AccessGrantDenied && grant.Connection == connID && grant.Person == person
	})
}
