package projects

import "time"

// Invite is a single-use invitation to join a project with a role. Only the digest of the token is kept.
type Invite struct {
	Digest    string    `json:"digest"`
	Project   string    `json:"project"`
	Role      Role      `json:"role"`
	Issuer    string    `json:"issuer"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// Expired reports whether the invitation is past its expiry at now.
func (i *Invite) Expired(now time.Time) bool {
	return !now.Before(i.ExpiresAt)
}
