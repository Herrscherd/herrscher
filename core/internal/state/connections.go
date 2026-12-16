package state

import (
	"errors"
	"fmt"
	"slices"
	"time"
)

const lastUsedGranularity = time.Minute

var (
	// ErrConnectionUnknown reports a connection that no store holds.
	ErrConnectionUnknown = errors.New("no such connection")
	// ErrConnectionInUse reports a change to a connection a live session uses.
	ErrConnectionInUse = errors.New("the connection is used by a live session")
	// ErrConnectionExists reports an add of a connection identifier that is already listed.
	ErrConnectionExists = errors.New("the connection already exists")
)

// ConnectionInUseError reports the session holding a connection that a change would break.
type ConnectionInUseError struct {
	Connection string
	Session    string
}

// Error names the connection and the session holding it.
func (e *ConnectionInUseError) Error() string {
	return fmt.Sprintf("%s: connection %q is used by session %q", ErrConnectionInUse, e.Connection, e.Session)
}

// Is matches ErrConnectionInUse, so callers can test the sentinel without the session.
func (e *ConnectionInUseError) Is(target error) bool {
	return target == ErrConnectionInUse
}

// ConnectionMark records the owner, default flag and last use that the daemon keeps about a connection, declared or computed.
type ConnectionMark struct {
	ID           string     `json:"id"`
	Type         string     `json:"type"`
	Owner        string     `json:"owner"`
	Declared     bool       `json:"declared,omitempty"`
	Default      bool       `json:"default,omitempty"`
	Subscription bool       `json:"subscription,omitempty"`
	LastUsed     *time.Time `json:"lastUsed,omitempty"`
}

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
	return fmt.Errorf("%w: %q", ErrConnectionUnknown, connID)
}

// SnapshotConnectionMarks returns a copy of the connection marks.
func (s *State) SnapshotConnectionMarks() []ConnectionMark {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]ConnectionMark(nil), s.ConnectionMarks...)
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
		return fmt.Errorf("%w: %q", ErrConnectionUnknown, connID)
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
		return fmt.Errorf("%w: %q", ErrConnectionExists, connID)
	}
	if s.personIndexLocked(owner) < 0 {
		return fmt.Errorf("%w: %q", ErrUnknownPerson, owner)
	}
	previous, previousShares := slices.Clone(s.ConnectionMarks), slices.Clone(s.Shares)
	mark := ConnectionMark{ID: connID, Type: connectionType, Owner: owner, Declared: true}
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
		return fmt.Errorf("%w: %q", ErrConnectionUnknown, connID)
	}
	if user, inUse := s.connectionUserLocked(connID); inUse {
		return &ConnectionInUseError{Connection: connID, Session: user}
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
		return fmt.Errorf("%w: %q", ErrConnectionUnknown, connID)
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
		return fmt.Errorf("%w: %q", ErrUnknownPerson, owner)
	}
	if idx := s.markIndexLocked(connID); idx >= 0 && s.ConnectionMarks[idx].Declared {
		return fmt.Errorf("%w: %q", ErrConnectionExists, connID)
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
	s.ConnectionMarks = append(s.ConnectionMarks, ConnectionMark{ID: connID, Type: connectionType, Owner: LocalPersonID})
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
