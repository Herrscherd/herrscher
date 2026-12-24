package organisation

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"time"
)

const (
	inviteTokenBytes = 32
	inviteLife       = 24 * time.Hour
)

// Invite is a single-use invitation to join an organisation. Only the digest of the token is kept.
type Invite struct {
	Digest    string    `json:"digest"`
	Org       string    `json:"org"`
	Role      Role      `json:"role"`
	Issuer    string    `json:"issuer"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// Expired reports whether the invitation is past its expiry at now.
func (i Invite) Expired(now time.Time) bool {
	return !now.Before(i.ExpiresAt)
}

// NewInviteToken returns a fresh invitation token. The daemon keeps only its InviteDigest.
func NewInviteToken() (string, error) {
	raw := make([]byte, inviteTokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw), nil
}

// InviteDigest is the value the daemon stores in place of an invitation token.
func InviteDigest(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
