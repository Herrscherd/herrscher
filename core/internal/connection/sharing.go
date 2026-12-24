package connection

import (
	"context"
	"errors"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
)

// ShareLedger keeps the shares. PutShareWhen writes a share if its connection is one of those computed returns or is declared, and if permit accepts the right actor holds on it at the time of the write.
type ShareLedger interface {
	ShareOf(connID, person string) (Share, bool)
	SnapshotShares() []Share
	PutShareWhen(share Share, computed func() (map[string]bool, error), actor string, permit func(Right) bool) error
	RemoveShare(shareID string) error
}

// Leases ends what the daemon has lent on a connection. The two methods that return a number count the leases they ended, and an empty connection in Revoke stands for every connection of the session.
type Leases interface {
	RevokeConnection(connID string)
	RevokePerson(connID, person string) int
	Revoke(connID, session string) int
}

// SharingNeeds is what the sharing of connections is built from.
type SharingNeeds struct {
	Messages  *clitext.Messages
	Directory *Directory
	Rights    *Rights
	Ledger    ShareLedger
	Leases    Leases
	Clock     func() time.Time
}

// Sharing lets the managers of a connection lend it to other people, and take it back.
type Sharing struct {
	needs SharingNeeds
}

// NewSharing builds the sharing over what it needs.
func NewSharing(needs SharingNeeds) *Sharing {
	return &Sharing{needs: needs}
}

// LevelNames lists the levels a connection can be shared at, from the lowest to the highest.
func LevelNames() []string {
	levels := []contracts.Level{contracts.LevelRead, contracts.LevelWrite, contracts.LevelSend, contracts.LevelAdmin}
	names := make([]string, 0, len(levels))
	for _, level := range levels {
		names = append(names, level.String())
	}
	return names
}

// Share lends the connection to a person at a level, and returns the identifier of the share. The leases they hold at another level end.
func (s *Sharing) Share(ctx context.Context, connID, person string, level contracts.Level) (string, error) {
	actor, permits, err := s.needs.Rights.writer(ctx)
	if err != nil {
		return "", err
	}
	author, err := s.needs.Rights.callers.Author(ctx)
	if err != nil {
		return "", err
	}
	share := Share{
		Connection: connID,
		Kind:       ShareToPerson,
		Target:     person,
		Level:      level,
		Origin:     ShareOriginCommand,
		GrantedBy:  author,
		CreatedAt:  s.needs.Clock(),
	}
	previous, held := s.needs.Ledger.ShareOf(connID, person)
	if err = s.needs.Ledger.PutShareWhen(share, s.needs.Directory.FoundIDs, actor, permits); err != nil {
		if errors.Is(err, ErrSharePermission) {
			return "", ErrRight
		}
		return "", Explain(s.needs.Messages, err, connID)
	}
	if held && previous.Level != level {
		s.needs.Leases.RevokePerson(connID, person)
	}
	return ShareID(connID, ShareToPerson, person), nil
}

// Unshare takes the connection back from a person. It returns the identifier of the share and the number of leases it ended.
func (s *Sharing) Unshare(ctx context.Context, connID, person string) (string, int, error) {
	if err := s.needs.Rights.Require(ctx, connID); err != nil {
		return "", 0, err
	}
	shareID := ShareID(connID, ShareToPerson, person)
	if err := s.needs.Ledger.RemoveShare(shareID); err != nil {
		return "", 0, err
	}
	return shareID, s.needs.Leases.RevokePerson(connID, person), nil
}

// Shares lists the shares of the connections the caller manages, or only those of connID when it is not empty.
func (s *Sharing) Shares(ctx context.Context, connID string) ([]Share, error) {
	manages, err := s.needs.Rights.Managed(ctx)
	if err != nil {
		return nil, err
	}
	recorded := s.needs.Ledger.SnapshotShares()
	shares := make([]Share, 0, len(recorded))
	for idx := range recorded {
		if share := &recorded[idx]; (connID == "" || share.Connection == connID) && manages(share.Connection) {
			shares = append(shares, *share)
		}
	}
	return shares, nil
}

// Revoke ends the leases of a session on a connection, and returns how many there were. Either of the two can be empty, and then stands for all.
func (s *Sharing) Revoke(ctx context.Context, connID, session string) (int, error) {
	if err := s.needs.Rights.RequireRevoke(ctx, connID, session); err != nil {
		return 0, err
	}
	return s.needs.Leases.Revoke(connID, session), nil
}
