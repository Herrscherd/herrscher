package state

import (
	"errors"
	"fmt"
	"time"
)

const lastUsedGranularity = time.Minute

// ErrConnectionUnknown reports a connection that is not registered.
var ErrConnectionUnknown = errors.New("no such connection")

// ErrConnectionExists reports an add of an identifier already registered.
var ErrConnectionExists = errors.New("the connection is already registered")

// ErrConnectionInUse reports a removal of a connection a live session uses.
var ErrConnectionInUse = errors.New("the connection is used by a live session")

// Connection is an external account the daemon acts through, referenced by its identifier and never carrying its secret.
type Connection struct {
	ID       string     `json:"id"`
	Type     string     `json:"type"`
	Owner    string     `json:"owner"`
	Default  bool       `json:"default,omitempty"`
	LastUsed *time.Time `json:"lastUsed,omitempty"`
	Source   string     `json:"source,omitempty"`
}

// SnapshotConnections returns a copy of the registered connections.
func (s *State) SnapshotConnections() []Connection {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Connection(nil), s.Connections...)
}

// FindConnection returns the connection with the given identifier.
func (s *State) FindConnection(connID string) (Connection, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if idx := s.connectionIndexLocked(connID); idx >= 0 {
		return s.Connections[idx], true
	}
	return Connection{}, false
}

// AddConnection registers a connection of a registered owner, moving the default of its owner and type when it is the default.
func (s *State) AddConnection(connection Connection) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.connectionIndexLocked(connection.ID) >= 0 {
		return fmt.Errorf("%w: %q", ErrConnectionExists, connection.ID)
	}
	if s.personIndexLocked(connection.Owner) < 0 {
		return fmt.Errorf("%w: %q", ErrUnknownPerson, connection.Owner)
	}
	if connection.Default {
		s.clearDefaultLocked(connection.Owner, connection.Type)
	}
	s.Connections = append(s.Connections, connection)
	return s.saveLocked()
}

// RemoveConnection drops a connection, reporting whether it was there, and refuses while a session names it.
func (s *State) RemoveConnection(connID string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := s.connectionIndexLocked(connID)
	if idx < 0 {
		return false, nil
	}
	for sessionIdx := range s.Sessions {
		if s.Sessions[sessionIdx].Connection == connID {
			return false, fmt.Errorf("%w: %q is used by session %q", ErrConnectionInUse, connID, s.Sessions[sessionIdx].Name)
		}
	}
	s.Connections = append(s.Connections[:idx], s.Connections[idx+1:]...)
	return true, s.saveLocked()
}

// BindSessionConnection records on the session the connection it resolves, the default of the local person for the type when none is set, and touches that connection.
func (s *State) BindSessionConnection(sessionName, connectionType string, now time.Time) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sessionIdx, found := s.sessionIndexLocked(sessionName)
	if !found {
		return "", fmt.Errorf("%w: %q", errNoSession, sessionName)
	}
	connID := s.Sessions[sessionIdx].Connection
	if connID == "" {
		connID = s.defaultConnectionIDLocked(LocalPersonID, connectionType)
	}
	if connID == "" {
		return "", nil
	}
	idx := s.connectionIndexLocked(connID)
	if idx < 0 {
		return "", fmt.Errorf("%w: %q", ErrConnectionUnknown, connID)
	}
	dirty := s.Sessions[sessionIdx].Connection != connID
	s.Sessions[sessionIdx].Connection = connID
	if touched(s.Connections[idx].LastUsed, now) {
		s.Connections[idx].LastUsed = &now
		dirty = true
	}
	if !dirty {
		return connID, nil
	}
	return connID, s.saveLocked()
}

// SetDefaultConnection makes the connection the default of its owner and type, taking the mark from the previous holder.
func (s *State) SetDefaultConnection(connID string) (Connection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := s.connectionIndexLocked(connID)
	if idx < 0 {
		return Connection{}, fmt.Errorf("%w: %q", ErrConnectionUnknown, connID)
	}
	s.clearDefaultLocked(s.Connections[idx].Owner, s.Connections[idx].Type)
	s.Connections[idx].Default = true
	return s.Connections[idx], s.saveLocked()
}

// TouchConnection records a resolution of the connection, writing at most once per minute.
func (s *State) TouchConnection(connID string, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := s.connectionIndexLocked(connID)
	if idx < 0 {
		return fmt.Errorf("%w: %q", ErrConnectionUnknown, connID)
	}
	if !touched(s.Connections[idx].LastUsed, now) {
		return nil
	}
	s.Connections[idx].LastUsed = &now
	return s.saveLocked()
}

func (s *State) connectionIndexLocked(connID string) int {
	for idx := range s.Connections {
		if s.Connections[idx].ID == connID {
			return idx
		}
	}
	return -1
}

func (s *State) defaultConnectionIDLocked(owner, connectionType string) string {
	for idx := range s.Connections {
		if s.Connections[idx].Owner == owner && s.Connections[idx].Type == connectionType && s.Connections[idx].Default {
			return s.Connections[idx].ID
		}
	}
	return ""
}

func touched(last *time.Time, now time.Time) bool {
	return last == nil || now.Sub(*last) >= lastUsedGranularity
}

func (s *State) clearDefaultLocked(owner, connectionType string) {
	for idx := range s.Connections {
		if s.Connections[idx].Owner == owner && s.Connections[idx].Type == connectionType {
			s.Connections[idx].Default = false
		}
	}
}
