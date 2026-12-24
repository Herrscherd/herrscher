package state

import (
	"fmt"
	"slices"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
)

const lastUsedGranularity = time.Minute

// ConnectionSubscription reports whether a connection was declared as a subscription login. Anything else, including a connection the marks do not hold, counts as an API key.
func (s *State) ConnectionSubscription(connID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for idx := range s.ConnectionMarks {
		if s.ConnectionMarks[idx].ID == connID {
			return s.ConnectionMarks[idx].Subscription
		}
	}
	return false
}

// SetConnectionSubscription records whether a declared connection is a subscription login, and persists.
func (s *State) SetConnectionSubscription(connID string, subscription bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for idx := range s.ConnectionMarks {
		if s.ConnectionMarks[idx].ID != connID {
			continue
		}
		previous := slices.Clone(s.ConnectionMarks)
		s.ConnectionMarks[idx].Subscription = subscription
		return s.saveOrRevertLocked(func() { s.ConnectionMarks = previous })
	}
	return fmt.Errorf("%w: %q", connection.ErrUnknown, connID)
}

// SnapshotConnectionMarks returns a copy of the connection marks.
func (s *State) SnapshotConnectionMarks() []connection.Mark {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]connection.Mark(nil), s.ConnectionMarks...)
}

// DefaultConnection returns the live default connection of an owner and a type, or an empty string.
func (s *State) DefaultConnection(owner, connectionType string, live map[string]bool) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	for idx := range s.ConnectionMarks {
		mark := s.ConnectionMarks[idx]
		if mark.Owner == owner && mark.Type == connectionType && mark.Default && live[mark.ID] {
			return mark.ID
		}
	}
	return ""
}

// SetDefaultConnection makes a live connection the default of its owner and type, and drops the default it replaces.
func (s *State) SetDefaultConnection(connID, connectionType string, computed func() (map[string]bool, error)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	live, err := s.liveLocked(computed)
	if err != nil {
		return err
	}
	if !live[connID] {
		return fmt.Errorf("%w: %q", connection.ErrUnknown, connID)
	}
	previous, previousShares := slices.Clone(s.ConnectionMarks), slices.Clone(s.Shares)
	idx := s.ensureMarkLocked(connID, connectionType)
	s.clearDefaultLocked(s.ConnectionMarks[idx].Owner, connectionType)
	s.ConnectionMarks[idx].Default = true
	s.pruneMarksLocked(live)
	return s.saveOrRevertLocked(func() { s.ConnectionMarks, s.Shares = previous, previousShares })
}

// AddDeclaredConnection stores a connection the daemon itself lists, owned by a registered person, and makes it the default of its owner and type when asked.
func (s *State) AddDeclaredConnection(connID, connectionType, owner string, makeDefault bool, computed func() (map[string]bool, error)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	live, err := s.liveLocked(computed)
	if err != nil {
		return err
	}
	if live[connID] {
		return fmt.Errorf("%w: %q", connection.ErrExists, connID)
	}
	if s.personIndexLocked(owner) < 0 {
		return organisation.UnknownPerson(owner)
	}
	previous, previousShares := slices.Clone(s.ConnectionMarks), slices.Clone(s.Shares)
	mark := connection.Mark{ID: connID, Type: connectionType, Owner: owner, Declared: true}
	if makeDefault {
		s.clearDefaultLocked(owner, connectionType)
		mark.Default = true
	}
	s.ConnectionMarks = append(s.ConnectionMarks, mark)
	s.dropSharesOfLocked(connID)
	return s.saveOrRevertLocked(func() { s.ConnectionMarks, s.Shares = previous, previousShares })
}

// CheckNewConnection reports whether an owner the daemon holds may take a connection identifier that no declared connection holds.
func (s *State) CheckNewConnection(connID, owner string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.checkNewLocked(connID, owner)
}

// AttachConnection records the owner of a connection the daemon has just stored, and makes it the default of that owner and type when asked.
func (s *State) AttachConnection(connID, connectionType, owner string, makeDefault bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkNewLocked(connID, owner); err != nil {
		return err
	}
	previous, previousShares := slices.Clone(s.ConnectionMarks), slices.Clone(s.Shares)
	idx := s.ensureMarkLocked(connID, connectionType)
	if s.ConnectionMarks[idx].Owner != owner {
		s.dropSharesOfLocked(connID)
	}
	if makeDefault {
		s.clearDefaultLocked(owner, connectionType)
	}
	s.ConnectionMarks[idx].Owner = owner
	s.ConnectionMarks[idx].Default = makeDefault
	s.ConnectionMarks[idx].LastUsed = nil
	return s.saveOrRevertLocked(func() { s.ConnectionMarks, s.Shares = previous, previousShares })
}

// HasDeclaredConnection reports whether connID is a connection the daemon holds as declared.
func (s *State) HasDeclaredConnection(connID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := s.markIndexLocked(connID)
	return idx >= 0 && s.ConnectionMarks[idx].Declared
}

// RemoveDeclaredConnection forgets a declared connection and its marks, unless a session is bound to it.
func (s *State) RemoveDeclaredConnection(connID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := s.markIndexLocked(connID)
	if idx < 0 || !s.ConnectionMarks[idx].Declared {
		return fmt.Errorf("%w: %q", connection.ErrUnknown, connID)
	}
	if user, inUse := s.connectionUserLocked(connID); inUse {
		return &connection.InUseError{Connection: connID, Session: user}
	}
	previousMarks := slices.Clone(s.ConnectionMarks)
	previousShares := slices.Clone(s.Shares)
	s.ConnectionMarks = append(s.ConnectionMarks[:idx], s.ConnectionMarks[idx+1:]...)
	s.dropSharesOfLocked(connID)
	return s.saveOrRevertLocked(func() {
		s.ConnectionMarks = previousMarks
		s.Shares = previousShares
	})
}

// TouchConnection records a resolution of a live connection, writing at most once per minute.
func (s *State) TouchConnection(connID, connectionType string, live map[string]bool, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !live[connID] {
		return fmt.Errorf("%w: %q", connection.ErrUnknown, connID)
	}
	if idx := s.markIndexLocked(connID); idx >= 0 && !touched(s.ConnectionMarks[idx].LastUsed, now) {
		return nil
	}
	previous := slices.Clone(s.ConnectionMarks)
	idx := s.ensureMarkLocked(connID, connectionType)
	s.ConnectionMarks[idx].LastUsed = &now
	return s.saveOrRevertLocked(func() { s.ConnectionMarks = previous })
}

// SetSessionConnection binds a session to a connection.
func (s *State) SetSessionConnection(sessionName, connID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sessionIdx, found := s.sessionIndexLocked(sessionName)
	if !found {
		return fmt.Errorf("%w: %q", errNoSession, sessionName)
	}
	return setAndSaveLocked(s, &s.Sessions[sessionIdx].Connection, connID)
}

func (s *State) liveLocked(computed func() (map[string]bool, error)) (map[string]bool, error) {
	ids, err := computed()
	if err != nil {
		return nil, err
	}
	live := make(map[string]bool, len(ids)+len(s.ConnectionMarks))
	for id := range ids {
		live[id] = true
	}
	for _, mark := range s.ConnectionMarks {
		if mark.Declared {
			live[mark.ID] = true
		}
	}
	return live, nil
}

func (s *State) checkNewLocked(connID, owner string) error {
	if s.personIndexLocked(owner) < 0 {
		return organisation.UnknownPerson(owner)
	}
	if idx := s.markIndexLocked(connID); idx >= 0 && s.ConnectionMarks[idx].Declared {
		return fmt.Errorf("%w: %q", connection.ErrExists, connID)
	}
	return nil
}

func (s *State) connectionUserLocked(connID string) (string, bool) {
	for idx := range s.Sessions {
		if s.Sessions[idx].Connection == connID {
			return s.Sessions[idx].Name, true
		}
	}
	return "", false
}

func (s *State) markIndexLocked(connID string) int {
	for idx := range s.ConnectionMarks {
		if s.ConnectionMarks[idx].ID == connID {
			return idx
		}
	}
	return -1
}

func (s *State) ensureMarkLocked(connID, connectionType string) int {
	if idx := s.markIndexLocked(connID); idx >= 0 {
		return idx
	}
	s.ConnectionMarks = append(s.ConnectionMarks, connection.Mark{ID: connID, Type: connectionType, Owner: authz.LocalPersonID})
	return len(s.ConnectionMarks) - 1
}

func (s *State) pruneMarksLocked(live map[string]bool) {
	kept := s.ConnectionMarks[:0]
	for _, mark := range s.ConnectionMarks {
		if live[mark.ID] {
			kept = append(kept, mark)
		}
	}
	s.ConnectionMarks = kept
	liveShares := s.Shares[:0]
	for idx := range s.Shares {
		if live[s.Shares[idx].Connection] {
			liveShares = append(liveShares, s.Shares[idx])
		}
	}
	s.Shares = liveShares
}

func (s *State) clearDefaultLocked(owner, connectionType string) {
	for idx := range s.ConnectionMarks {
		if s.ConnectionMarks[idx].Owner == owner && s.ConnectionMarks[idx].Type == connectionType {
			s.ConnectionMarks[idx].Default = false
		}
	}
}

func touched(last *time.Time, now time.Time) bool {
	return last == nil || now.Sub(*last) >= lastUsedGranularity
}
