package connection

import (
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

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
	ErrSharePermission = localized.NewSentinel(clitext.StateFaultSharePermission, "herrscher: the share was refused: its writer does not hold the right on this connection")
)

// Share lets a target use a connection at a level, within a scope. It is not a secret: it lives beside the connection marks.
type Share struct {
	ID         string          `json:"id"`
	Connection string          `json:"connection"`
	Kind       string          `json:"kind"`
	Target     string          `json:"target"`
	Level      contracts.Level `json:"level"`
	Origin     string          `json:"origin"`
	GrantedBy  string          `json:"grantedBy"`
	CreatedAt  time.Time       `json:"createdAt"`
	LastUsed   *time.Time      `json:"lastUsed,omitempty"`
}

// ShareID is the identifier of the share of a connection toward one target.
func ShareID(connID, kind, target string) string {
	return connID + "/" + kind + refSeparator + target
}

// Right is what a person may do on a connection, resolved from its owner, the organisation that owns it and the shares.
type Right struct {
	Holds   bool
	Manages bool
	Kept    bool
	Shared  bool
	Share   Share
}

// Administers reports whether the person may change the connection and its shares: its owner, an admin of its organisation, or a person it is shared with as an admin.
func (r Right) Administers() bool {
	return r.Manages || r.Shared && r.Share.Level == contracts.LevelAdmin
}

// Level is the level the person uses the connection at, and whether they hold one at all.
func (r Right) Level() (contracts.Level, bool) {
	switch {
	case r.Manages:
		return contracts.LevelAdmin, true
	case r.Holds:
		return contracts.LevelSend, true
	case r.Shared:
		return r.Share.Level, true
	}
	return 0, false
}

// ThroughShare reports whether a share alone gives the person their level.
func (r Right) ThroughShare() bool {
	return r.Shared && !r.Manages && !r.Holds
}

// The kinds of persisted answer to an access question: a grant spent by the next lease, or a refusal that stops the question from being asked again.
const (
	GrantOnce   = "once"
	GrantDenied = "denied"
)

// Grant is a persisted answer to an access question, valid until Expires. A once grant is spent by the first lease of its level; a denial stops the question from being asked again until it expires.
type Grant struct {
	Connection string          `json:"connection"`
	Person     string          `json:"person"`
	Kind       string          `json:"kind"`
	Level      contracts.Level `json:"level,omitempty"`
	Expires    time.Time       `json:"expires"`
}
