package state

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"time"
)

const inviteTokenBytes = 32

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

func dropExpired[T any](items []T, expiry func(T) time.Time, now time.Time) []T {
	return slices.DeleteFunc(slices.Clone(items), func(item T) bool { return !now.Before(expiry(item)) })
}
