package state

import (
	"errors"
	"fmt"
	"slices"
	"time"
)

// Kinds of target a share can name, and the origins a share records.
const (
	ShareToPerson  = "person"
	ShareToProject = "project"
	ShareToAgent   = "agent"
	ShareToOrg     = "org"

	ShareOriginCommand = "command"
	ShareOriginAlways  = "always"
	ShareOriginChat    = "chat"
)

var (
	// ErrShareUnknown reports a share that no store holds.
	ErrShareUnknown = errors.New("herrscher: no share of this connection with this target")
	// ErrShareTargetUnknown reports a share whose person or project no store holds.
	ErrShareTargetUnknown = errors.New("herrscher: no person or project of that name: the share is not created")
	// ErrShareKindUnsupported reports a share toward a kind of target the daemon does not keep yet.
	ErrShareKindUnsupported = errors.New("herrscher: the daemon does not share with an organization yet")
)

// Share lets a target use a connection at a level, within a scope. It is not a secret: it lives beside the connection marks.
type Share struct {
	ID         string     `json:"id"`
	Connection string     `json:"connection"`
	Kind       string     `json:"kind"`
	Target     string     `json:"target"`
	Level      string     `json:"level"`
	Scope      string     `json:"scope,omitempty"`
	Origin     string     `json:"origin"`
	GrantedBy  string     `json:"grantedBy"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsed   *time.Time `json:"lastUsed,omitempty"`
}

// ShareID is the identifier of the share of a connection toward one target.
func ShareID(connection, kind, target string) string {
	return connection + "/" + kind + ":" + target
}

// SnapshotShares returns a copy of the shares.
func (s *State) SnapshotShares() []Share {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.Shares)
}

// ConnectionOwner returns the person who owns a connection, the local person when no mark says otherwise.
func (s *State) ConnectionOwner(connID string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if idx := s.markIndexLocked(connID); idx >= 0 && s.ConnectionMarks[idx].Owner != "" {
		return s.ConnectionMarks[idx].Owner
	}
	return LocalPersonID
}

// ShareOf returns the share a person holds on a connection, if one does.
func (s *State) ShareOf(connID, person string) (Share, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for idx := range s.Shares {
		share := s.Shares[idx]
		if share.Connection == connID && share.Kind == ShareToPerson && share.Target == person {
			return share, true
		}
	}
	return Share{}, false
}

// PutShare stores a share of a live connection, replacing the share of the same target, and checks that its target exists.
func (s *State) PutShare(share Share, computed func() (map[string]bool, error)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkShareLocked(share, computed); err != nil {
		return err
	}
	share.ID = ShareID(share.Connection, share.Kind, share.Target)
	previous := slices.Clone(s.Shares)
	if idx := s.shareIndexLocked(share.ID); idx >= 0 {
		share.CreatedAt = s.Shares[idx].CreatedAt
		share.LastUsed = s.Shares[idx].LastUsed
		s.Shares[idx] = share
	} else {
		s.Shares = append(s.Shares, share)
	}
	return s.saveOrRevertLocked(func() { s.Shares = previous })
}

// CheckShare reports whether PutShare would accept the share, without storing it.
func (s *State) CheckShare(share Share, computed func() (map[string]bool, error)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.checkShareLocked(share, computed)
}

func (s *State) checkShareLocked(share Share, computed func() (map[string]bool, error)) error {
	live, err := s.liveLocked(computed)
	if err != nil {
		return err
	}
	if !live[share.Connection] {
		return fmt.Errorf("%w: %q", ErrConnectionUnknown, share.Connection)
	}
	return s.checkShareTargetLocked(share.Kind, share.Target)
}

// RemoveShare forgets a share by its identifier.
func (s *State) RemoveShare(shareID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := s.shareIndexLocked(shareID)
	if idx < 0 {
		return fmt.Errorf("%w: %q", ErrShareUnknown, shareID)
	}
	previous := slices.Clone(s.Shares)
	s.Shares = append(s.Shares[:idx], s.Shares[idx+1:]...)
	return s.saveOrRevertLocked(func() { s.Shares = previous })
}

// TouchShare records that a lease was issued from a share, writing at most once per minute.
func (s *State) TouchShare(shareID string, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := s.shareIndexLocked(shareID)
	if idx < 0 {
		return fmt.Errorf("%w: %q", ErrShareUnknown, shareID)
	}
	if !touched(s.Shares[idx].LastUsed, now) {
		return nil
	}
	previous := slices.Clone(s.Shares)
	s.Shares[idx].LastUsed = &now
	return s.saveOrRevertLocked(func() { s.Shares = previous })
}

func (s *State) shareIndexLocked(shareID string) int {
	for idx := range s.Shares {
		if s.Shares[idx].ID == shareID {
			return idx
		}
	}
	return -1
}

func (s *State) checkShareTargetLocked(kind, target string) error {
	switch kind {
	case ShareToPerson:
		if s.personIndexLocked(target) < 0 {
			return fmt.Errorf("%w: %q", ErrShareTargetUnknown, target)
		}
	case ShareToProject:
		if !slices.ContainsFunc(s.Projects, func(project Project) bool { return project.Name == target }) {
			return fmt.Errorf("%w: %q", ErrShareTargetUnknown, target)
		}
	case ShareToAgent:
	default:
		return fmt.Errorf("%w: %q", ErrShareKindUnsupported, kind)
	}
	return nil
}

func (s *State) dropSharesOfLocked(connID string) {
	kept := s.Shares[:0]
	for idx := range s.Shares {
		if s.Shares[idx].Connection != connID {
			kept = append(kept, s.Shares[idx])
		}
	}
	s.Shares = kept
}
