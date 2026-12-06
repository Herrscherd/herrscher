package state

import (
	"errors"
	"fmt"
	"time"
)

const lastUsedGranularity = time.Minute

// ErrConnectionUnknown reports a connection that no store holds.
var ErrConnectionUnknown = errors.New("no such connection")

// ErrConnectionInUse reports a change to a connection a live session uses.
var ErrConnectionInUse = errors.New("the connection is used by a live session")

// ConnectionMark is the metadata the daemon keeps about a connection whose existence is computed from its store.
type ConnectionMark struct {
	ID       string     `json:"id"`
	Type     string     `json:"type"`
	Default  bool       `json:"default,omitempty"`
	LastUsed *time.Time `json:"lastUsed,omitempty"`
}

// SnapshotConnectionMarks returns a copy of the connection marks.
func (s *State) SnapshotConnectionMarks() []ConnectionMark {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]ConnectionMark(nil), s.ConnectionMarks...)
}

// DefaultConnection returns the live default connection of a type, or an empty string.
func (s *State) DefaultConnection(connectionType string, live map[string]bool) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	for idx := range s.ConnectionMarks {
		mark := s.ConnectionMarks[idx]
		if mark.Type == connectionType && mark.Default && live[mark.ID] {
			return mark.ID
		}
	}
	return ""
}

// SetDefaultConnection makes a live connection the default of its type.
func (s *State) SetDefaultConnection(connID, connectionType string, live map[string]bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !live[connID] {
		return fmt.Errorf("%w: %q", ErrConnectionUnknown, connID)
	}
	s.clearDefaultLocked(connectionType)
	idx := s.markIndexLocked(connID)
	if idx < 0 {
		s.ConnectionMarks = append(s.ConnectionMarks, ConnectionMark{ID: connID, Type: connectionType})
		idx = len(s.ConnectionMarks) - 1
	}
	s.ConnectionMarks[idx].Default = true
	s.pruneMarksLocked(live)
	return s.saveLocked()
}

// TouchConnection records a resolution of a live connection, writing at most once per minute.
func (s *State) TouchConnection(connID, connectionType string, live map[string]bool, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !live[connID] {
		return fmt.Errorf("%w: %q", ErrConnectionUnknown, connID)
	}
	idx := s.markIndexLocked(connID)
	if idx < 0 {
		s.ConnectionMarks = append(s.ConnectionMarks, ConnectionMark{ID: connID, Type: connectionType})
		idx = len(s.ConnectionMarks) - 1
	}
	if !touched(s.ConnectionMarks[idx].LastUsed, now) {
		return nil
	}
	s.ConnectionMarks[idx].LastUsed = &now
	s.pruneMarksLocked(live)
	return s.saveLocked()
}

// SetSessionConnection binds a session to a connection.
func (s *State) SetSessionConnection(sessionName, connID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sessionIdx, found := s.sessionIndexLocked(sessionName)
	if !found {
		return fmt.Errorf("%w: %q", errNoSession, sessionName)
	}
	s.Sessions[sessionIdx].Connection = connID
	return s.saveLocked()
}

// ConnectionUser returns the name of a session bound to the connection, if any.
func (s *State) ConnectionUser(connID string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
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

func (s *State) pruneMarksLocked(live map[string]bool) {
	kept := s.ConnectionMarks[:0]
	for _, mark := range s.ConnectionMarks {
		if live[mark.ID] {
			kept = append(kept, mark)
		}
	}
	s.ConnectionMarks = kept
}

func (s *State) clearDefaultLocked(connectionType string) {
	for idx := range s.ConnectionMarks {
		if s.ConnectionMarks[idx].Type == connectionType {
			s.ConnectionMarks[idx].Default = false
		}
	}
}

func touched(last *time.Time, now time.Time) bool {
	return last == nil || now.Sub(*last) >= lastUsedGranularity
}
