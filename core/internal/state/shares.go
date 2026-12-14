package state

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

// The kind of target a share names, and the origins a share can carry: a command, an answer of "always" to an access question, or an accepted chat request.
const (
	ShareToPerson      = "person"
	ShareOriginCommand = "command"
	ShareOriginAlways  = "always"
	ShareOriginChat    = "chat"
)

var (
	// ErrShareUnknown reports a share that no store holds.
	ErrShareUnknown = localized.NewSentinel(clitext.HostFaultConnectionShareUnknown, "herrscher: no share of this connection with this target")
	// ErrShareTargetUnknown reports a share whose person no store holds.
	ErrShareTargetUnknown = localized.NewSentinel(clitext.HostFaultConnectionShareTargetUnknown, "herrscher: no person with that identifier: the share is not created")
	// ErrShareKindUnsupported reports a share toward a kind of target the daemon does not keep yet.
	ErrShareKindUnsupported = localized.NewSentinel(clitext.HostFaultConnectionShareKind, "herrscher: the daemon only shares a connection with a person")
	// ErrSharePermission reports a share refused because its writer does not hold the right the caller asked for.
	ErrSharePermission = errors.New("herrscher: the share was refused: its writer does not hold the right on this connection")
)

// Share lets a target use a connection at a level, within a scope. It is not a secret: it lives beside the connection marks.
type Share struct {
	ID         string     `json:"id"`
	Connection string     `json:"connection"`
	Kind       string     `json:"kind"`
	Target     string     `json:"target"`
	Level      string     `json:"level"`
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
	return s.ownerLocked(connID)
}

func (s *State) ownerLocked(connID string) string {
	if idx := s.markIndexLocked(connID); idx >= 0 && s.ConnectionMarks[idx].Owner != "" {
		return s.ConnectionMarks[idx].Owner
	}
	return LocalPersonID
}

// ShareOf returns the share a person holds on a connection, if one does. It does not check that the person still has access to the connection: use RightOn for that.
func (s *State) ShareOf(connID, person string) (Share, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.shareOfLocked(connID, person)
}

func (s *State) shareOfLocked(connID, person string) (Share, bool) {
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
	return s.putShareLocked(share, computed)
}

// PutShareWhen stores a share only while permit accepts the right actor holds on its connection, the check and the write sharing one lock.
func (s *State) PutShareWhen(share Share, computed func() (map[string]bool, error), actor string, permit func(Right) bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !permit(s.rightOnLocked(share.Connection, actor)) {
		return ErrSharePermission
	}
	return s.putShareLocked(share, computed)
}

func (s *State) putShareLocked(share Share, computed func() (map[string]bool, error)) error {
	if err := s.checkShareLocked(share, computed); err != nil {
		return err
	}
	share.ID = ShareID(share.Connection, share.Kind, share.Target)
	previous, previousGrants := slices.Clone(s.Shares), slices.Clone(s.AccessGrants)
	if idx := s.shareIndexLocked(share.ID); idx >= 0 {
		share.CreatedAt = s.Shares[idx].CreatedAt
		share.LastUsed = s.Shares[idx].LastUsed
		s.Shares[idx] = share
	} else {
		s.Shares = append(s.Shares, share)
	}
	s.clearDenialLocked(share.Connection, share.Target)
	s.AccessGrants = liveGrants(s.AccessGrants, time.Now())
	return s.saveOrRevertLocked(func() { s.Shares, s.AccessGrants = previous, previousGrants })
}

func (s *State) checkShareLocked(share Share, computed func() (map[string]bool, error)) error {
	live, err := s.liveLocked(computed)
	if err != nil {
		return err
	}
	if !live[share.Connection] {
		return fmt.Errorf("%w: %q", ErrConnectionUnknown, share.Connection)
	}
	if err := s.checkShareTargetLocked(share.Kind, share.Target); err != nil {
		return err
	}
	if share.Kind == ShareToPerson && !s.rightOnLocked(share.Connection, share.Target).Kept {
		return ErrConnectionNotMember
	}
	return nil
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
	default:
		return fmt.Errorf("%w: %q", ErrShareKindUnsupported, kind)
	}
	return nil
}

func (s *State) ensureShareOriginsLocked() bool {
	dirty := false
	for idx := range s.Shares {
		if s.Shares[idx].Origin == "" {
			s.Shares[idx].Origin = ShareOriginCommand
			dirty = true
		}
	}
	return dirty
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
