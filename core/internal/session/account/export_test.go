package account

import (
	"time"

	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
)

func HostFault(err error) error { return hostFault(err) }

func RequireBackend(session Session) error { return requireBackend(session) }

type Bounds struct {
	Check   time.Duration
	Carry   time.Duration
	Uncarry time.Duration
}

func DefaultBounds() Bounds {
	limits := defaultBounds()
	return Bounds{Check: limits.check, Carry: limits.carry, Uncarry: limits.uncarry}
}

func NewRemoteWithin(host string, remote sessionmove.RemoteWorktree, limits Bounds) Remote {
	return Remote{host: host, remote: remote, bounds: bounds{check: limits.Check, carry: limits.Carry, uncarry: limits.Uncarry}}
}
